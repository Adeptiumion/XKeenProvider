package services

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"xkeen-provider/internal/configs"
	"xkeen-provider/internal/models"
	"xkeen-provider/internal/services/helpers"
	"xkeen-provider/pkg/interfaces"
	"xkeen-provider/pkg/utils"
)

// journalSize — максимальное число записей в каждом журнале.
const journalSize = 200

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

	fetcher   textFetcher
	subConv   interfaces.SubscriptionConverter
	converter interfaces.ConverterService
	netStats  interfaces.NetStatsService
	version   interfaces.XrayVersionDetectorService

	xkeenBin string
	run      func(ctx context.Context, name string, args ...string) ([]byte, error)

	mu      sync.RWMutex
	nodes   []models.Node
	warmMu  sync.Mutex
	warming atomic.Bool

	checks  *Journal[models.CheckEntry]
	warmups *Journal[models.WarmupEntry]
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
		xkeenBin:         helpers.FindXkeen(),
		run:              helpers.RunCommand,
		checks:           NewJournal[models.CheckEntry](journalSize),
		warmups:          NewJournal[models.WarmupEntry](journalSize),
	}
}

// Start запускает фоновый прогрев и цикл авто-подбора до отмены ctx.
func (s *XKeenServiceImpl) Start(ctx context.Context) {
	s.ensureConfig()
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

// ensureConfig создаёт config.json со значениями по умолчанию (включая
// версию приложения), если файла ещё нет.
func (s *XKeenServiceImpl) ensureConfig() {
	if _, err := os.Stat(s.configPath); err == nil {
		return
	}
	if err := s.saveConfig(configs.NewConfig()); err != nil {
		utils.Warn("не удалось создать config.json: " + err.Error())
	}
}

func (s *XKeenServiceImpl) loadConfig() (configs.Config, error) {
	data, err := os.ReadFile(s.configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return configs.NewConfig(), nil
		}
		return configs.Config{}, err
	}
	var cfg configs.Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return configs.NewConfig(), nil
	}
	cfg.SanitizeInterval()
	return cfg, nil
}

func (s *XKeenServiceImpl) saveConfig(cfg configs.Config) error {
	cfg.SanitizeInterval()
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return utils.AtomicWriteFile(s.configPath, data)
}

func (s *XKeenServiceImpl) saveSubscription(sub configs.Subscription) error {
	data, err := json.MarshalIndent(sub, "", "  ")
	if err != nil {
		return err
	}
	return utils.AtomicWriteFile(s.subscriptionPath, data)
}

// loadSubscription читает subscription.json.
func (s *XKeenServiceImpl) loadSubscription() (configs.Subscription, error) {
	data, err := os.ReadFile(s.subscriptionPath)
	if err != nil {
		if os.IsNotExist(err) {
			return configs.Subscription{}, nil
		}
		return configs.Subscription{}, err
	}
	var sub configs.Subscription
	if err := json.Unmarshal(data, &sub); err != nil {
		return configs.Subscription{}, nil
	}
	return sub, nil
}

// loadCachedNodes восстанавливает узлы из subscription.json при старте.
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

// ------------------------- настройки ------------------------------------

// Configure задаёт путь к каталогу конфигов Xray.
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

// LoadSource принимает URL подписки или одиночную vless-ссылку.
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
	sub := configs.Subscription{URL: source, Links: links, Raw: rawCache, UpdatedAt: time.Now()}
	if err := s.saveSubscription(sub); err != nil {
		return err
	}
	s.setNodes(nodes)
	utils.Info("подписка обновлена: " + helpers.Itoa(len(nodes)) + " узлов")
	return nil
}

// fetchRaw загружает текст подписки (HTTP или прямая ссылка).
func (s *XKeenServiceImpl) fetchRaw(ctx context.Context, source string) (string, error) {
	if helpers.IsHTTPURL(source) {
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
	if err := s.probeExitIP(ctx, &nodes[index]); err != nil {
		s.setNodes(nodes)
		return err
	}
	s.setNodes(nodes)
	return nil
}

// probeExitIP проверяет один узел микроподключением и мутирует его.
func (s *XKeenServiceImpl) probeExitIP(ctx context.Context, node *models.Node) error {
	node.Checked = true
	stat, err := s.netStats.ProbeExitIP(ctx, node.Outbound)
	if err != nil {
		node.ExitIP = ""
		node.ExitPing = nil
		return err
	}
	node.ExitIP = stat.ExitIP
	node.ExitPing = stat.ExitPing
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
	utils.Info("warm-up начат: " + helpers.Itoa(len(nodes)) + " узлов")

	results := make([]models.WarmupResult, 0, len(nodes))
	alive := 0
	for i := range nodes {
		err := s.probeExitIP(ctx, &nodes[i])
		if err == nil {
			alive++
		}
		results = append(results, models.WarmupResult{
			Node:   nodes[i].Name,
			OK:     err == nil,
			ExitIP: nodes[i].ExitIP,
			Ping:   nodes[i].ExitPing,
			Error:  helpers.ErrString(err),
		})
		s.setNodes(nodes) // инкрементально, чтобы UI видел прогресс
	}
	s.warmups.Add(models.WarmupEntry{
		Time:    time.Now(),
		Total:   len(nodes),
		Alive:   alive,
		Results: results,
	})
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
	if err := s.applyOutbound(cfg, node.Outbound); err != nil {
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
	if interval < configs.MinInterval {
		interval = configs.DefaultInterval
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
	idx := helpers.IndexByKey(s.snapshot(), s.actualActive(cfg))
	if idx >= 0 && cfg.ConfigDir != "" {
		if err := s.applyOutbound(cfg, s.snapshot()[idx].Outbound); err != nil {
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

// applyOutbound пишет 04_outbounds.json и перезапускает ядро.
func (s *XKeenServiceImpl) applyOutbound(cfg configs.Config, outbound models.Outbound) error {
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

// ------------------------- состояние ------------------------------------

// Version возвращает версию приложения (из config.json) и поддерживаемую
// версию Xray.
func (s *XKeenServiceImpl) Version() (string, string) {
	cfg, _ := s.loadConfig()
	return cfg.EffectiveVersion(), models.SupportedXray
}

// State возвращает состояние панели для UI.
func (s *XKeenServiceImpl) State(ctx context.Context) (models.State, error) {
	cfg, err := s.loadConfig()
	if err != nil {
		return models.State{}, err
	}
	public := make([]models.Node, 0, len(s.snapshot()))
	for _, n := range s.snapshot() {
		n.Outbound = nil // тяжёлый outbound не отдаём в UI
		public = append(public, n)
	}
	return models.State{
		Version:   cfg.EffectiveVersion(),
		Xray:      models.SupportedXray,
		XrayWarn:  s.xrayWarning(ctx),
		ConfigDir: cfg.ConfigDir,
		Source:    cfg.Source,
		Nodes:     public,
		Active:    s.actualActive(cfg),
		Auto:      cfg.Auto,
		Interval:  cfg.Interval,
		Enabled:   cfg.Enabled,
		Running:   s.isRunning(ctx),
		Warming:   s.warming.Load(),
	}, nil
}

// xrayWarning возвращает предупреждение, если установленное ядро не совпадает
// с поддерживаемой версией.
func (s *XKeenServiceImpl) xrayWarning(ctx context.Context) string {
	v, err := s.version.Detect(ctx)
	switch {
	case err != nil:
		return "не удалось определить версию Xray (ожидается " + models.SupportedXray + ")"
	case !v.Supported():
		return "ядро Xray " + v.Raw + " не совпадает с ожидаемой " + models.SupportedXray + " — возможна несовместимость"
	default:
		return ""
	}
}

// isRunning сообщает, запущен ли процесс Xray.
func (s *XKeenServiceImpl) isRunning(ctx context.Context) bool {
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

// actualActive — реально применённый узел по 04_outbounds.json, а не по кэшу.
func (s *XKeenServiceImpl) actualActive(cfg configs.Config) string {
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
	idx := helpers.IndexByKey(nodes, s.actualActive(cfg))
	if idx < 0 {
		s.WarmUp(ctx)
		s.switchToBest(cfg)
		return
	}

	_ = s.probeExitIP(ctx, &nodes[idx])
	s.setNodes(nodes)

	alive := nodes[idx].ExitPing != nil
	s.checks.Add(models.CheckEntry{
		Time:  time.Now(),
		Kind:  "check",
		Node:  nodes[idx].Name,
		Host:  nodes[idx].Host,
		Alive: alive,
		Ping:  nodes[idx].ExitPing,
	})
	if alive {
		return // жив — полный прогрев не нужен
	}

	utils.Warn("авто-тик: активный узел " + nodes[idx].Name + " мёртв — полный прогрев")
	s.WarmUp(ctx)
	s.switchToBest(cfg)
}

// autoDelay возвращает паузу до следующего тика.
func (s *XKeenServiceImpl) autoDelay() time.Duration {
	cfg, _ := s.loadConfig()
	return time.Duration(max(cfg.Interval, configs.MinInterval)) * time.Second
}

// switchToBest выбирает лучший живой узел, применяет его и пишет в журнал
// проверок смену хоста с кандидатами.
func (s *XKeenServiceImpl) switchToBest(cfg configs.Config) {
	candidates := s.livingCandidates()
	if len(candidates) == 0 {
		s.checks.Add(models.CheckEntry{Time: time.Now(), Kind: "switch", Error: "нет живых узлов"})
		return
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return helpers.IntPtrVal(candidates[i].ExitPing) < helpers.IntPtrVal(candidates[j].ExitPing)
	})
	best := candidates[0]

	cs := make([]models.Candidate, 0, len(candidates))
	for _, n := range candidates {
		cs = append(cs, models.Candidate{Name: n.Name, Host: n.Host, IP: n.IP, Ping: n.Ping, Exit: n.ExitPing})
	}

	if best.Key == s.actualActive(cfg) {
		utils.Info("авто: лучший уже активен, переключение не нужно")
		return
	}
	if err := s.applyOutbound(cfg, best.Outbound); err != nil {
		s.checks.Add(models.CheckEntry{Time: time.Now(), Kind: "switch", Candidates: cs, Chosen: best.Name, Error: err.Error()})
		return
	}
	cfg.Active = best.Key
	_ = s.saveConfig(cfg)

	s.checks.Add(models.CheckEntry{
		Time:       time.Now(),
		Kind:       "switch",
		Node:       best.Name,
		Host:       best.Host,
		Candidates: cs,
		Chosen:     best.Name,
	})
	utils.Info("авто-переключение: " + best.Name)
}

// livingCandidates возвращает живые узлы, пригодные для переключения
// (сначала не-Россия, затем все живые).
func (s *XKeenServiceImpl) livingCandidates() []models.Node {
	alive := func(n models.Node) bool { return n.ExitPing != nil }

	var foreign []models.Node
	var all []models.Node
	for _, n := range s.snapshot() {
		if !alive(n) {
			continue
		}
		if strings.Contains(n.Name, "Россия") {
			all = append(all, n)
		} else {
			foreign = append(foreign, n)
		}
	}
	if len(foreign) > 0 {
		return foreign
	}
	return all
}

// ------------------------- журналы -------------------------------------

// Checks возвращает журнал проверок соединения.
func (s *XKeenServiceImpl) Checks() []models.CheckEntry {
	return s.checks.List()
}

// Warmups возвращает журнал прогревов.
func (s *XKeenServiceImpl) Warmups() []models.WarmupEntry {
	return s.warmups.List()
}
