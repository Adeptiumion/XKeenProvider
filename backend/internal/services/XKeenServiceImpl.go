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

	progress atomic.Int32
	stageMu  sync.RWMutex
	stage    string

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
	s.restoreProxy(context.Background())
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

// restoreProxy поднимает прокси при старте, если он был включён до перезапуска.
func (s *XKeenServiceImpl) restoreProxy(ctx context.Context) {
	cfg, err := s.loadConfig()
	if err != nil || !cfg.Enabled {
		return
	}
	if err := s.Enable(ctx); err != nil {
		utils.Warn("не удалось восстановить прокси при старте: " + err.Error())
	}
}

// ------------------------- прогресс -------------------------------------

// setProgress обновляет процент и подпись текущего прогресса.
func (s *XKeenServiceImpl) setProgress(p int, stage string) {
	s.progress.Store(int32(p))
	s.stageMu.Lock()
	s.stage = stage
	s.stageMu.Unlock()
}

// Progress возвращает текущий процент прогресса (0-100) и подпись этапа.
func (s *XKeenServiceImpl) Progress() (int, string) {
	s.stageMu.RLock()
	st := s.stage
	s.stageMu.RUnlock()
	return int(s.progress.Load()), st
}

// ------------------------- хранилище -----------------------------------

// ensureConfig создаёт config.json со значениями по умолчанию, если его нет.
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

// LoadSource принимает URL подписки, загружает её и делает полный прогрев.
func (s *XKeenServiceImpl) LoadSource(ctx context.Context, source string) error {
	source = strings.TrimSpace(source)
	if source == "" {
		return fmt.Errorf("пустое значение")
	}
	if err := s.reload(ctx, source); err != nil {
		return err
	}
	s.WarmUp(ctx)
	return nil
}

// Refresh перечитывает подписку и делает полный прогрев (как Load).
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
	s.WarmUp(ctx)
	return nil
}

// reload загружает источник, конвертирует узлы и сохраняет подписку.
func (s *XKeenServiceImpl) reload(ctx context.Context, source string) error {
	s.setProgress(5, "загрузка подписки")
	raw, err := s.fetchRaw(ctx, source)
	if err != nil {
		return err
	}
	s.setProgress(20, "разбор подписки")
	nodes, err := s.converter.ConvertSubscription(ctx, raw)
	if err != nil {
		return err
	}
	links, _ := s.subConv.Extract(ctx, raw)

	cfg, err := s.loadConfig()
	if err != nil {
		return err
	}
	cfg.Source = source
	cfg.Active = ""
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
	s.setProgress(40, "подписка загружена")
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

// ------------------------- измерения ------------------------------------

// Ping — лёгкий повторный пинг всех узлов.
func (s *XKeenServiceImpl) Ping(ctx context.Context) error {
	nodes := s.snapshot()
	s.reping(ctx, nodes)
	s.setNodes(nodes)
	return nil
}

// CheckExitIP проверяет узел по индексу микроподключением и пингом.
func (s *XKeenServiceImpl) CheckExitIP(ctx context.Context, index int) error {
	nodes := s.snapshot()
	if index < 0 || index >= len(nodes) {
		return fmt.Errorf("нет такого узла")
	}
	if err := s.checkNode(ctx, &nodes[index]); err != nil {
		s.setNodes(nodes)
		return err
	}
	s.setNodes(nodes)
	return nil
}

// checkNode проверяет один узел (микроподключение + пинг) и мутирует его.
func (s *XKeenServiceImpl) checkNode(ctx context.Context, node *models.Node) error {
	node.Checked = true
	ip, err := s.netStats.ProbeExitIP(ctx, node.Outbound)
	if err != nil {
		node.ExitIP = ""
		node.Ping = nil
		return err
	}
	node.ExitIP = ip
	ms, err := s.netStats.Ping(ctx, ip)
	if err != nil {
		node.Ping = nil
		return err
	}
	node.Ping = helpers.IntPtr(ms)
	return nil
}

// WarmUp — полный прогрев: микроподключения последовательно (один xray за раз),
// затем пинги параллельно. Обновляет прогресс и пишет журнал.
func (s *XKeenServiceImpl) WarmUp(ctx context.Context) {
	if !s.warmMu.TryLock() {
		return // уже идёт
	}
	defer s.warmMu.Unlock()

	s.warming.Store(true)
	defer s.warming.Store(false)

	nodes := s.snapshot()
	total := len(nodes)
	if total == 0 {
		return
	}
	utils.Info("warm-up начат: " + helpers.Itoa(total) + " узлов")

	// 1) Микроподключения — последовательно.
	for i := range nodes {
		if err := s.checkNode(ctx, &nodes[i]); err != nil {
			utils.Warn("микроподключение " + nodes[i].Name + ": " + err.Error())
		}
		s.setProgress(40+(i+1)*50/total, "прогрев")
	}

	// 2) Пинги по реальным адресам — параллельно.
	var wg sync.WaitGroup
	for i := range nodes {
		if nodes[i].ExitIP == "" {
			continue
		}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if ms, err := s.netStats.Ping(ctx, nodes[i].ExitIP); err == nil {
				nodes[i].Ping = helpers.IntPtr(ms)
			} else {
				nodes[i].Ping = nil
			}
		}(i)
	}
	wg.Wait()
	s.setProgress(100, "")

	results := make([]models.WarmupResult, total)
	alive := 0
	for i := range nodes {
		ok := nodes[i].Ping != nil
		if ok {
			alive++
		}
		results[i] = models.WarmupResult{
			Node:  nodes[i].Name,
			OK:    ok,
			Ping:  nodes[i].Ping,
			Error: helpers.PingError(nodes[i].Ping),
		}
	}
	s.setNodes(nodes)
	s.warmups.Add(models.WarmupEntry{
		Time:    time.Now(),
		Total:   total,
		Alive:   alive,
		Results: results,
	})
	utils.Info("warm-up завершён")
}

// reping — лёгкий пинг известных реальных адресов (без микроподключений).
func (s *XKeenServiceImpl) reping(ctx context.Context, nodes []models.Node) {
	total := 0
	for _, n := range nodes {
		if n.ExitIP != "" {
			total++
		}
	}
	if total == 0 {
		s.setProgress(100, "")
		return
	}
	s.setProgress(0, "пинг")

	var done atomic.Int32
	var wg sync.WaitGroup
	for i := range nodes {
		if nodes[i].ExitIP == "" {
			continue
		}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if ms, err := s.netStats.Ping(ctx, nodes[i].ExitIP); err == nil {
				nodes[i].Ping = helpers.IntPtr(ms)
			} else {
				nodes[i].Ping = nil
			}
			done.Add(1)
			s.progress.Store(int32(int(done.Load()) * 100 / total))
		}(i)
	}
	wg.Wait()
	s.setProgress(100, "")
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
	if err := s.runXKeen(ctx, "-stop", true); err != nil {
		utils.Warn("xkeen -stop: " + err.Error())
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
	running := s.isRunning(ctx)
	active := ""
	if cfg.Enabled && running {
		active = s.actualActive(cfg)
	}
	public := make([]models.Node, 0, len(s.snapshot()))
	for _, n := range s.snapshot() {
		n.Outbound = nil
		public = append(public, n)
	}
	return models.State{
		Version:   cfg.EffectiveVersion(),
		Xray:      models.SupportedXray,
		XrayWarn:  s.xrayWarning(ctx),
		ConfigDir: cfg.ConfigDir,
		Source:    cfg.Source,
		Nodes:     public,
		Active:    active,
		Auto:      cfg.Auto,
		Interval:  cfg.Interval,
		Enabled:   cfg.Enabled,
		Running:   running,
		Warming:   s.warming.Load(),
	}, nil
}

// xrayWarning возвращает предупреждение, если установленное ядро не совпадает.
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
			if n.Port == port && host == n.ExitIP {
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

	_ = s.checkNode(ctx, &nodes[idx])
	s.setNodes(nodes)

	alive := nodes[idx].Ping != nil
	s.checks.Add(models.CheckEntry{
		Time:  time.Now(),
		Kind:  "check",
		Node:  nodes[idx].Name,
		Host:  nodes[idx].Host,
		Alive: alive,
		Ping:  nodes[idx].Ping,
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

// switchToBest выбирает лучший живой узел, применяет его и пишет в журнал.
func (s *XKeenServiceImpl) switchToBest(cfg configs.Config) {
	candidates := s.livingCandidates()
	if len(candidates) == 0 {
		s.checks.Add(models.CheckEntry{Time: time.Now(), Kind: "switch", Error: "нет живых узлов"})
		return
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return helpers.IntPtrVal(candidates[i].Ping) < helpers.IntPtrVal(candidates[j].Ping)
	})
	best := candidates[0]

	cs := make([]models.Candidate, 0, len(candidates))
	for _, n := range candidates {
		cs = append(cs, models.Candidate{Name: n.Name, Host: n.Host, IP: n.ExitIP, Ping: n.Ping})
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

// livingCandidates возвращает живые узлы, пригодные для переключения.
func (s *XKeenServiceImpl) livingCandidates() []models.Node {
	alive := func(n models.Node) bool { return n.Ping != nil }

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
