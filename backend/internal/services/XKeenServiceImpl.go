package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"xkeen-provider/internal/models"
	"xkeen-provider/pkg/interfaces"
	"xkeen-provider/pkg/utils"
)

// authSaltBytes — длина соли пароля в байтах.
const authSaltBytes = 8

// textFetcher — локальный контракт загрузчика текста подписки.
type textFetcher interface {
	Fetch(ctx context.Context, url string) (string, error)
}

// XKeenServiceImpl — сервис XKeen: управление прокси-ядром, подпиской и конфигом.
//
// Оркестратор приложения: использует SubscriptionConverter для извлечения
// ссылок, ConverterService для конвертации в узлы, NetStatsService для
// измерения пинга/адресов и XrayVersionDetectorService для определения ядра.
type XKeenServiceImpl struct {
	configPath       string
	subscriptionPath string

	fetcher     textFetcher
	subConv     interfaces.SubscriptionConverter
	converter   interfaces.ConverterService
	netStats    interfaces.NetStatsService
	version     interfaces.XrayVersionDetectorService

	xkeenBin string
	run      func(ctx context.Context, name string, args ...string) ([]byte, error)

	mu     sync.RWMutex
	nodes  []models.Node
	warmMu sync.Mutex
	warming atomic.Bool
}

// NewXKeenService создаёт сервис XKeen со всеми зависимостями.
func NewXKeenService(
	configPath, subscriptionPath string,
	fetcher textFetcher,
	subConv interfaces.SubscriptionConverter,
	converter interfaces.ConverterService,
	netStats interfaces.NetStatsService,
	version interfaces.XrayVersionDetectorService,
) *XKeenServiceImpl {
	return &XKeenServiceImpl{
		configPath:       configPath,
		subscriptionPath: subscriptionPath,
		fetcher:          fetcher,
		subConv:          subConv,
		converter:        converter,
		netStats:         netStats,
		version:          version,
		xkeenBin:         findXkeen(),
		run:              runCommand,
	}
}

// Start запускает фоновый прогрев и цикл авто-подбора до отмены ctx.
func (s *XKeenServiceImpl) Start(ctx context.Context) {
	s.loadCachedNodes(context.Background())
	s.WarmUp(context.Background())
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(s.autoDelay()):
			s.AutoTick(context.Background())
		}
	}
}

// ------------------------- хранилище -----------------------------------

func (s *XKeenServiceImpl) loadConfig() (models.Config, error) {
	data, err := os.ReadFile(s.configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return models.NewConfig(), nil
		}
		return models.Config{}, err
	}
	var cfg models.Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return models.NewConfig(), nil
	}
	cfg.SanitizeInterval()
	return cfg, nil
}

func (s *XKeenServiceImpl) saveConfig(cfg models.Config) error {
	cfg.SanitizeInterval()
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return utils.AtomicWriteFile(s.configPath, data)
}

func (s *XKeenServiceImpl) saveSubscription(sub models.Subscription) error {
	data, err := json.MarshalIndent(sub, "", "  ")
	if err != nil {
		return err
	}
	return utils.AtomicWriteFile(s.subscriptionPath, data)
}

// loadSubscription читает subscription.json.
func (s *XKeenServiceImpl) loadSubscription() (models.Subscription, error) {
	data, err := os.ReadFile(s.subscriptionPath)
	if err != nil {
		if os.IsNotExist(err) {
			return models.Subscription{}, nil
		}
		return models.Subscription{}, err
	}
	var sub models.Subscription
	if err := json.Unmarshal(data, &sub); err != nil {
		return models.Subscription{}, nil
	}
	return sub, nil
}

// loadCachedNodes восстанавливает узлы из subscription.json при старте —
// после перезагрузки панель показывает серверы без повторной загрузки из сети.
func (s *XKeenServiceImpl) loadCachedNodes(ctx context.Context) {
	sub, err := s.loadSubscription()
	if err != nil {
		return
	}
	raw := strings.Join(sub.Links, "\n")
	if raw == "" {
		raw = sub.Raw
	}
	if raw == "" {
		return
	}
	nodes, err := s.converter.ConvertSubscription(ctx, raw)
	if err != nil {
		utils.Warn("не удалось восстановить узлы из subscription.json")
		return
	}
	s.setNodes(nodes)
}

// snapshot возвращает копию текущего списка узлов.
func (s *XKeenServiceImpl) snapshot() []models.Node {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]models.Node, len(s.nodes))
	copy(out, s.nodes)
	return out
}

// setNodes сохраняет список узлов.
func (s *XKeenServiceImpl) setNodes(nodes []models.Node) {
	s.mu.Lock()
	s.nodes = nodes
	s.mu.Unlock()
}

// ------------------------- авторизация ---------------------------------

// AuthStatus сообщает, настроены ли учётные данные панели.
func (s *XKeenServiceImpl) AuthStatus(_ context.Context) bool {
	cfg, _ := s.loadConfig()
	return cfg.PasswordHash != ""
}

// ConfigureAuth создаёт логин/пароль (однократно).
func (s *XKeenServiceImpl) ConfigureAuth(_ context.Context, username, password string) error {
	cfg, err := s.loadConfig()
	if err != nil {
		return err
	}
	if cfg.PasswordHash != "" {
		return fmt.Errorf("учётные данные уже заданы")
	}
	username = strings.TrimSpace(username)
	if len(username) < 3 {
		return fmt.Errorf("логин должен быть не короче 3 символов")
	}
	if len(password) < 6 {
		return fmt.Errorf("пароль должен быть не короче 6 символов")
	}
	saltBytes := make([]byte, authSaltBytes)
	if _, err := rand.Read(saltBytes); err != nil {
		return err
	}
	salt := hex.EncodeToString(saltBytes)
	cfg.Username = username
	cfg.PasswordSalt = salt
	cfg.PasswordHash = hashPassword(password, salt)
	return s.saveConfig(cfg)
}

// CheckCredentials проверяет Basic-авторизацию.
func (s *XKeenServiceImpl) CheckCredentials(_ context.Context, username, password string) bool {
	cfg, _ := s.loadConfig()
	if cfg.PasswordHash == "" {
		return true
	}
	return username == cfg.Username && verifyPassword(password, cfg.PasswordSalt, cfg.PasswordHash)
}

// ------------------------- настройки ------------------------------------

// Configure задаёт путь к каталогу конфигов Xray (04_outbounds.json).
func (s *XKeenServiceImpl) Configure(_ context.Context, path string) error {
	dir := strings.TrimSpace(path)
	if dir == "" {
		return fmt.Errorf("каталог не задан")
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("каталог не найден: %s", dir)
	}
	cfg, err := s.loadConfig()
	if err != nil {
		return err
	}
	cfg.ConfigDir = dir
	return s.saveConfig(cfg)
}

// ------------------------- подписка ------------------------------------

// LoadSource принимает URL подписки или одиночную vless/trojan-ссылку.
func (s *XKeenServiceImpl) LoadSource(ctx context.Context, source string) error {
	source = strings.TrimSpace(source)
	if source == "" {
		return fmt.Errorf("пустое значение")
	}
	if err := s.reload(ctx, source); err != nil {
		return err
	}
	cfg, _ := s.loadConfig()
	cfg.Active = ""
	return s.saveConfig(cfg)
}

// Refresh перечитывает подписку, обновляет узлы и запускает микроподключения.
func (s *XKeenServiceImpl) Refresh(ctx context.Context) error {
	cfg, err := s.loadConfig()
	if err != nil {
		return err
	}
	if cfg.Source == "" {
		return fmt.Errorf("источник не задан")
	}
	if err := s.reload(ctx, cfg.Source); err != nil {
		return err
	}
	go s.WarmUp(context.Background())
	return nil
}

// reload загружает источник, конвертирует узлы и сохраняет подписку.
func (s *XKeenServiceImpl) reload(ctx context.Context, source string) error {
	raw, err := s.fetchRaw(ctx, source)
	if err != nil {
		return err
	}
	nodes, err := s.converter.ConvertSubscription(ctx, raw)
	if err != nil {
		return err
	}
	// Ссылки нужны только для кэша; у JSON-конфигов их нет.
	links, _ := s.subConv.Extract(ctx, raw)
	cfg, err := s.loadConfig()
	if err != nil {
		return err
	}
	s.carryOver(s.snapshot(), nodes)
	s.assignPings(ctx, nodes)
	cfg.Source = source
	if err := s.saveConfig(cfg); err != nil {
		return err
	}
	rawCache := ""
	if len(links) == 0 {
		rawCache = raw
	}
	if err := s.saveSubscription(models.Subscription{URL: source, Links: links, Raw: rawCache, UpdatedAt: time.Now()}); err != nil {
		return err
	}
	s.setNodes(nodes)
	utils.Info("подписка обновлена: " + itoa(len(nodes)) + " узлов")
	return nil
}

// fetchRaw загружает текст подписки (HTTP или прямая ссылка).
func (s *XKeenServiceImpl) fetchRaw(ctx context.Context, source string) (string, error) {
	if isHTTPURL(source) {
		return s.fetcher.Fetch(ctx, source)
	}
	return source, nil
}

// assignPings раскладывает результаты TCP-проб по узлам.
func (s *XKeenServiceImpl) assignPings(ctx context.Context, nodes []models.Node) {
	stats := s.netStats.PingMany(ctx, nodes)
	for i := range nodes {
		nodes[i].IP = stats[i].RealIP
		nodes[i].Ping = stats[i].Ping
	}
}

// carryOver переносит известные exit IP/пинг/checked на новые узлы.
func (s *XKeenServiceImpl) carryOver(old, newNodes []models.Node) {
	cache := make(map[string]struct {
		ip      string
		ping    *int
		checked bool
	})
	for _, n := range old {
		if n.Checked {
			cache[n.Name] = struct {
				ip      string
				ping    *int
				checked bool
			}{ip: n.ExitIP, ping: n.ExitPing, checked: true}
		}
	}
	for i := range newNodes {
		if c, ok := cache[newNodes[i].Name]; ok {
			newNodes[i].ExitIP = c.ip
			newNodes[i].ExitPing = c.ping
			newNodes[i].Checked = c.checked
		}
	}
}

// ------------------------- измерения ------------------------------------

// Ping измеряет TCP-пинг и реальные адреса всех узлов.
func (s *XKeenServiceImpl) Ping(ctx context.Context) error {
	nodes := s.snapshot()
	s.assignPings(ctx, nodes)
	s.setNodes(nodes)
	return nil
}

// CheckExitIP проверяет узел по индексу реальным микроподключением.
func (s *XKeenServiceImpl) CheckExitIP(ctx context.Context, index int) error {
	nodes := s.snapshot()
	if index < 0 || index >= len(nodes) {
		return fmt.Errorf("нет такого узла")
	}
	node := &nodes[index]
	if err := s.probeExitIP(ctx, node); err != nil {
		s.setNodes(nodes)
		return err
	}
	s.setNodes(nodes)
	return nil
}

// probeExitIP проверяет один узел микроподключением и мутирует его.
func (s *XKeenServiceImpl) probeExitIP(ctx context.Context, node *models.Node) error {
	outbound, problem := s.adaptOutbound(node.Outbound)
	node.Checked = true
	if problem != "" {
		node.ExitIP = ""
		node.ExitPing = nil
		utils.Warn("exit ip " + node.Name + ": несовместим (" + problem + ")")
		return fmt.Errorf("%s", problem)
	}
	stat, err := s.netStats.ProbeExitIP(ctx, outbound)
	if err != nil {
		node.ExitIP = ""
		node.ExitPing = nil
		utils.Warn("exit ip " + node.Name + ": " + err.Error())
		return err
	}
	node.ExitIP = stat.ExitIP
	node.ExitPing = stat.ExitPing
	utils.Info("exit ip " + node.Name + ": " + stat.ExitIP)
	return nil
}

// WarmUp — полный прогрев: микроподключение через каждый узел.
func (s *XKeenServiceImpl) WarmUp(ctx context.Context) {
	if !s.warmMu.TryLock() {
		return // уже идёт
	}
	defer s.warmMu.Unlock()

	s.warming.Store(true)
	defer s.warming.Store(false)

	nodes := s.snapshot()
	if len(nodes) == 0 {
		return
	}
	utils.Info("warm-up начат: " + itoa(len(nodes)) + " узлов")
	for i := range nodes {
		_ = s.probeExitIP(ctx, &nodes[i])
		s.setNodes(nodes) // инкрементально, чтобы UI видел прогресс
	}
	utils.Info("warm-up завершён")
}

// ------------------------- применение ----------------------------------

// Apply применяет узел по индексу (пишет 04_outbounds.json и перезапускает).
func (s *XKeenServiceImpl) Apply(ctx context.Context, index int) error {
	cfg, err := s.loadConfig()
	if err != nil {
		return err
	}
	if cfg.ConfigDir == "" {
		return fmt.Errorf("сначала укажи путь к конфигам")
	}
	nodes := s.snapshot()
	if index < 0 || index >= len(nodes) {
		return fmt.Errorf("нет такого узла")
	}
	node := nodes[index]
	utils.Info("применяю узел " + node.Name + " (" + node.Key + ")")
	outbound, problem := s.adaptOutbound(node.Outbound)
	if problem != "" {
		return fmt.Errorf("%s", problem)
	}
	if err := s.applyOutbound(cfg, outbound); err != nil {
		utils.Warn("не удалось применить узел: " + err.Error())
		return err
	}
	cfg.Active = node.Key
	cfg.Enabled = true
	utils.Info("узел применён: " + node.Name)
	return s.saveConfig(cfg)
}

// SetAuto включает/выключает авто-подбор с заданным периодом.
func (s *XKeenServiceImpl) SetAuto(_ context.Context, enabled bool, interval int) error {
	cfg, err := s.loadConfig()
	if err != nil {
		return err
	}
	cfg.Auto = enabled
	if interval < models.MinInterval {
		interval = models.DefaultInterval
	}
	cfg.Interval = interval
	return s.saveConfig(cfg)
}

// Enable включает прокси: применяет активный узел или стартует xkeen.
func (s *XKeenServiceImpl) Enable(ctx context.Context) error {
	cfg, err := s.loadConfig()
	if err != nil {
		return err
	}
	idx := indexByKey(s.snapshot(), s.actualActive(cfg))
	if idx >= 0 && cfg.ConfigDir != "" {
		node := s.snapshot()[idx]
		outbound, problem := s.adaptOutbound(node.Outbound)
		if problem != "" {
			return fmt.Errorf("%s", problem)
		}
		if err := s.applyOutbound(cfg, outbound); err != nil {
			return err
		}
	} else if err := s.runXKeen(ctx, "-start", false); err != nil {
		return err
	}
	cfg.Enabled = true
	return s.saveConfig(cfg)
}

// Disable выключает прокси (xkeen -stop), конфиг не удаляется.
func (s *XKeenServiceImpl) Disable(ctx context.Context) error {
	if err := s.runXKeen(ctx, "-stop", false); err != nil {
		return err
	}
	cfg, err := s.loadConfig()
	if err != nil {
		return err
	}
	cfg.Enabled = false
	return s.saveConfig(cfg)
}

// Restart перезапускает xkeen.
func (s *XKeenServiceImpl) Restart(ctx context.Context) error {
	return s.runXKeen(ctx, "-restart", true)
}

// IsRunning сообщает, запущен ли процесс Xray.
func (s *XKeenServiceImpl) IsRunning(ctx context.Context) bool {
	out, err := s.run(ctx, "ps")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, "xray") && !strings.Contains(line, "xkprovider") {
			return true
		}
	}
	return false
}

// applyOutbound пишет 04_outbounds.json и перезапускает ядро.
func (s *XKeenServiceImpl) applyOutbound(cfg models.Config, outbound models.Outbound) error {
	payload := models.NewOutboundsCfg(outbound)
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	if err := utils.AtomicWriteFile(filepath.Join(cfg.ConfigDir, "04_outbounds.json"), data); err != nil {
		return err
	}
	return s.runXKeen(context.Background(), "-restart", true)
}

// runXKeen выполняет `xkeen <arg>` с проверкой кода возврата (по требованию).
func (s *XKeenServiceImpl) runXKeen(ctx context.Context, arg string, check bool) error {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()

	utils.Info("xkeen " + arg)
	out, err := s.run(ctx, s.xkeenBin, arg)
	if err != nil {
		if !check {
			utils.Warn("xkeen " + arg + ": " + err.Error())
			return nil
		}
		detail := strings.TrimSpace(string(out))
		if len(detail) > 300 {
			detail = detail[len(detail)-300:]
		}
		utils.Warn("xkeen " + arg + ": ошибка — " + err.Error() + " " + detail)
		return fmt.Errorf("xkeen %s: %v %s", arg, err, detail)
	}
	utils.Info("xkeen " + arg + ": ok")
	return nil
}

// adaptOutbound адаптирует outbound под установленную версию ядра.
func (s *XKeenServiceImpl) adaptOutbound(outbound models.Outbound) (models.Outbound, string) {
	v, _ := s.version.Detect(context.Background())
	return models.AdaptOutbound(outbound, v)
}

// ------------------------- состояние ------------------------------------

// State возвращает состояние панели для UI.
func (s *XKeenServiceImpl) State(ctx context.Context) (models.State, error) {
	cfg, err := s.loadConfig()
	if err != nil {
		return models.State{}, err
	}
	v, _ := s.version.Detect(ctx)
	transport := "splithttp"
	if v.XHttp {
		transport = "xhttp"
	}
	public := make([]models.Node, 0, len(s.snapshot()))
	for _, n := range s.snapshot() {
		n.Outbound = nil // тяжёлый outbound не отдаём в UI
		public = append(public, n)
	}
	return models.State{
		ConfigDir:     cfg.ConfigDir,
		Source:        cfg.Source,
		Nodes:         public,
		Active:        s.actualActive(cfg),
		Auto:          cfg.Auto,
		Interval:      cfg.Interval,
		Enabled:       cfg.Enabled,
		Running:       s.IsRunning(ctx),
		Warming:       s.warming.Load(),
		XrayVersion:   v.Raw,
		XrayTransport: transport,
	}, nil
}

// actualActive — реально применённый узел по 04_outbounds.json, а не по кэшу.
func (s *XKeenServiceImpl) actualActive(cfg models.Config) string {
	if cfg.ConfigDir == "" {
		return cfg.Active
	}
	data, err := os.ReadFile(filepath.Join(cfg.ConfigDir, "04_outbounds.json"))
	if err != nil {
		return cfg.Active
	}
	var payload models.OutboundsCfg
	if err := json.Unmarshal(data, &payload); err != nil {
		return cfg.Active
	}
	for _, ob := range payload.Outbounds {
		if ob.Tag() != models.ProxyTag {
			continue
		}
		host, port, ok := ob.Endpoint()
		if !ok {
			return cfg.Active
		}
		for _, n := range s.snapshot() {
			if n.Host == host && n.Port == port {
				return n.Key
			}
		}
		for _, n := range s.snapshot() {
			if n.Port == port && (host == n.IP || host == n.ExitIP) {
				return n.Key
			}
		}
	}
	return cfg.Active
}

// ------------------------- авто-режим -----------------------------------

// AutoTick — один шаг авто-подбора.
func (s *XKeenServiceImpl) AutoTick(ctx context.Context) {
	cfg, err := s.loadConfig()
	if err != nil || !cfg.Auto || !cfg.Enabled || cfg.ConfigDir == "" {
		return
	}
	nodes := s.snapshot()
	if len(nodes) == 0 {
		return
	}
	idx := indexByKey(nodes, s.actualActive(cfg))
	if idx < 0 {
		utils.Info("авто-тик: активного узла нет — полный прогрев")
		s.WarmUp(ctx)
		s.switchToBest(cfg)
		return
	}
	utils.Debug("авто-тик: проверяю активный узел " + nodes[idx].Name)
	_ = s.probeExitIP(ctx, &nodes[idx])
	s.setNodes(nodes)
	if nodes[idx].ExitPing != nil {
		utils.Debug("авто-тик: активный узел жив (" + itoa(intPtrVal(nodes[idx].ExitPing)) + "мс)")
		return // жив — полный прогрев не нужен
	}
	utils.Warn("авто-тик: активный узел " + nodes[idx].Name + " мёртв — полный прогрев")
	s.WarmUp(ctx)
	s.switchToBest(cfg)
}

// autoDelay возвращает паузу до следующего тика.
func (s *XKeenServiceImpl) autoDelay() time.Duration {
	cfg, _ := s.loadConfig()
	return time.Duration(max(cfg.Interval, models.MinInterval)) * time.Second
}

// switchToBest выбирает лучший живой узел и применяет, если он не активный.
func (s *XKeenServiceImpl) switchToBest(cfg models.Config) {
	var candidates []models.Node
	for _, n := range s.snapshot() {
		if n.ExitPing != nil && n.Problem == "" && !strings.Contains(n.Name, "Россия") {
			candidates = append(candidates, n)
		}
	}
	if len(candidates) == 0 {
		for _, n := range s.snapshot() {
			if n.ExitPing != nil && n.Problem == "" {
				candidates = append(candidates, n)
			}
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return intPtrVal(candidates[i].ExitPing) < intPtrVal(candidates[j].ExitPing)
	})
	if len(candidates) == 0 {
		utils.Warn("авто: нет живых узлов")
		return
	}
	best := candidates[0]
	utils.Info("авто: живых кандидатов " + itoa(len(candidates)) + ", лучший " + best.Name + " (" + itoa(intPtrVal(best.ExitPing)) + "мс)")
	if best.Key == s.actualActive(cfg) {
		utils.Info("авто: лучший уже активен, переключение не нужно")
		return
	}
	outbound, problem := s.adaptOutbound(best.Outbound)
	if problem != "" {
		utils.Warn("авто-переключение пропущено: " + problem)
		return
	}
	if err := s.applyOutbound(cfg, outbound); err != nil {
		utils.Warn("авто-переключение не удалось: " + err.Error())
		return
	}
	cfg.Active = best.Key
	_ = s.saveConfig(cfg)
	utils.Info("авто-переключение: " + best.Name)
}
