// Package service содержит оркестратор приложения: управление подпиской,
// прокси-ядром, измерением узлов, авто-подбором и журналами.
package service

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

	"xkeen-provider/internal/convert"
	"xkeen-provider/internal/fetch"
	"xkeen-provider/internal/model"
	"xkeen-provider/internal/netstat"
	"xkeen-provider/internal/store"
	"xkeen-provider/internal/version"
	"xkeen-provider/internal/xray"
	"xkeen-provider/pkg/logger"
)

// Service — публичный контракт сервиса, используемый HTTP-обработчиками.
type Service interface {
	Configure(path string) error
	LoadSource(source string) error
	Refresh() error
	Ping() error
	CheckExitIP(index int) error
	Apply(index int) error
	SetAuto(enabled bool, interval int) error
	Enable() error
	Disable() error
	Restart() error
	State() (model.State, error)
	Checks() []model.CheckEntry
	Warmups() []model.WarmupEntry
}

// fetcher — локальный контракт загрузчика текста подписки.
type fetcher interface {
	Get(ctx context.Context, url string) (string, error)
}

// journalSize — максимальное число записей в каждом журнале.
const journalSize = 200

// XKeen — сервис XKeen.
type XKeen struct {
	store   *store.Store
	netstat *netstat.Service
	fetch   fetcher

	mu      sync.RWMutex
	nodes   []model.Node
	warmMu  sync.Mutex
	warming atomic.Bool

	checks  *journal[model.CheckEntry]
	warmups *journal[model.WarmupEntry]

	verMu    sync.Mutex
	verAt    time.Time
	verRaw   string
	verMatch bool
}

// New собирает сервис со всеми зависимостями.
func New(st *store.Store, net *netstat.Service, f fetcher) *XKeen {
	if f == nil {
		f = fetch.New(30 * time.Second)
	}
	return &XKeen{
		store:   st,
		netstat: net,
		fetch:   f,
		checks:  newJournal[model.CheckEntry](journalSize),
		warmups: newJournal[model.WarmupEntry](journalSize),
	}
}

// Start запускает фоновый прогрев и цикл авто-подбора до отмены ctx.
func (s *XKeen) Start(ctx context.Context) {
	s.loadCachedNodes()
	s.WarmUp()
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(s.autoDelay()):
			s.AutoTick()
		}
	}
}

// ------------------------- хранилище -----------------------------------

// snapshot возвращает копию текущего списка узлов.
func (s *XKeen) snapshot() []model.Node {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Node, len(s.nodes))
	copy(out, s.nodes)
	return out
}

// setNodes сохраняет список узлов.
func (s *XKeen) setNodes(nodes []model.Node) {
	s.mu.Lock()
	s.nodes = nodes
	s.mu.Unlock()
}

// loadCachedNodes восстанавливает узлы из subscription.json при старте.
func (s *XKeen) loadCachedNodes() {
	sub, err := s.store.LoadSubscription()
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
	nodes, err := convert.ParseSubscription(raw, "")
	if err != nil {
		logger.Warn("не удалось восстановить узлы из subscription.json")
		return
	}
	s.setNodes(nodes)
}

// ------------------------- настройки ------------------------------------

// Configure задаёт путь к каталогу конфигов Xray.
func (s *XKeen) Configure(path string) error {
	dir := strings.TrimSpace(path)
	if dir == "" {
		return fmt.Errorf("каталог не задан")
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return fmt.Errorf("каталог не найден: %s", dir)
	}
	cfg, err := s.store.LoadConfig()
	if err != nil {
		return err
	}
	cfg.ConfigDir = dir
	return s.store.SaveConfig(cfg)
}

// ------------------------- подписка ------------------------------------

// LoadSource принимает URL подписки или одиночную vless-ссылку.
func (s *XKeen) LoadSource(source string) error {
	source = strings.TrimSpace(source)
	if source == "" {
		return fmt.Errorf("пустое значение")
	}
	if err := s.reload(source); err != nil {
		return err
	}
	cfg, _ := s.store.LoadConfig()
	cfg.Active = ""
	return s.store.SaveConfig(cfg)
}

// Refresh перечитывает подписку и запускает прогрев в фоне.
func (s *XKeen) Refresh() error {
	cfg, err := s.store.LoadConfig()
	if err != nil {
		return err
	}
	if cfg.Source == "" {
		return fmt.Errorf("источник не задан")
	}
	if err := s.reload(cfg.Source); err != nil {
		return err
	}
	go s.WarmUp()
	return nil
}

// reload загружает источник, конвертирует узлы и сохраняет подписку.
func (s *XKeen) reload(source string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	raw, err := s.fetchRaw(ctx, source)
	if err != nil {
		return err
	}
	nodes, err := convert.ParseSubscription(raw, "")
	if err != nil {
		return err
	}
	links := extractLinksForCache(raw)

	s.carryOver(s.snapshot(), nodes)
	s.assignPings(nodes)

	cfg, err := s.store.LoadConfig()
	if err != nil {
		return err
	}
	cfg.Source = source
	if err := s.store.SaveConfig(cfg); err != nil {
		return err
	}

	rawCache := ""
	if len(links) == 0 {
		rawCache = raw
	}
	sub := model.Subscription{URL: source, Links: links, Raw: rawCache, UpdatedAt: time.Now()}
	if err := s.store.SaveSubscription(sub); err != nil {
		return err
	}
	s.setNodes(nodes)
	logger.Info("подписка обновлена: " + itoa(len(nodes)) + " узлов")
	return nil
}

// fetchRaw загружает текст подписки (HTTP или прямая ссылка).
func (s *XKeen) fetchRaw(ctx context.Context, source string) (string, error) {
	if strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://") {
		return s.fetch.Get(ctx, source)
	}
	return source, nil
}

// assignPings раскладывает результаты TCP-проб по узлам.
func (s *XKeen) assignPings(nodes []model.Node) {
	stats := s.netstat.PingMany(context.Background(), nodes)
	for i := range nodes {
		nodes[i].IP = stats[i].RealIP
		nodes[i].Ping = stats[i].Ping
	}
}

// carryOver переносит известные exit IP/пинг/checked на новые узлы по имени.
func (s *XKeen) carryOver(old, newNodes []model.Node) {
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
func (s *XKeen) Ping() error {
	nodes := s.snapshot()
	s.assignPings(nodes)
	s.setNodes(nodes)
	return nil
}

// CheckExitIP проверяет узел по индексу микроподключением.
func (s *XKeen) CheckExitIP(index int) error {
	nodes := s.snapshot()
	if index < 0 || index >= len(nodes) {
		return fmt.Errorf("нет такого узла")
	}
	if err := s.probeExitIP(&nodes[index]); err != nil {
		s.setNodes(nodes)
		return err
	}
	s.setNodes(nodes)
	return nil
}

// probeExitIP проверяет один узел микроподключением и мутирует его.
func (s *XKeen) probeExitIP(node *model.Node) error {
	node.Checked = true
	stat, err := s.netstat.ProbeExitIP(context.Background(), node.Outbound)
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
func (s *XKeen) WarmUp() {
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
	logger.Info("warm-up начат: " + itoa(len(nodes)) + " узлов")

	results := make([]model.WarmupResult, 0, len(nodes))
	alive := 0
	for i := range nodes {
		err := s.probeExitIP(&nodes[i])
		if err == nil {
			alive++
		}
		results = append(results, model.WarmupResult{
			Node:   nodes[i].Name,
			OK:     err == nil,
			ExitIP: nodes[i].ExitIP,
			Ping:   nodes[i].ExitPing,
			Error:  errString(err),
		})
		s.setNodes(nodes) // инкрементально, чтобы UI видел прогресс
	}
	s.warmups.Add(model.WarmupEntry{
		Time:    time.Now(),
		Total:   len(nodes),
		Alive:   alive,
		Results: results,
	})
	logger.Info("warm-up завершён")
}

// ------------------------- применение ----------------------------------

// Apply применяет узел по индексу (пишет 04_outbounds.json и перезапускает).
func (s *XKeen) Apply(index int) error {
	cfg, err := s.store.LoadConfig()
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
	if err := s.applyOutbound(cfg, node.Outbound); err != nil {
		return err
	}
	cfg.Active = node.Key
	cfg.Enabled = true
	return s.store.SaveConfig(cfg)
}

// SetAuto включает/выключает авто-подбор с заданным периодом.
func (s *XKeen) SetAuto(enabled bool, interval int) error {
	cfg, err := s.store.LoadConfig()
	if err != nil {
		return err
	}
	cfg.Auto = enabled
	if interval < model.MinInterval {
		interval = model.DefaultInterval
	}
	cfg.Interval = interval
	return s.store.SaveConfig(cfg)
}

// Enable включает прокси: применяет активный узел или стартует xkeen.
func (s *XKeen) Enable() error {
	cfg, err := s.store.LoadConfig()
	if err != nil {
		return err
	}
	idx := indexByKey(s.snapshot(), s.actualActive(cfg))
	if idx >= 0 && cfg.ConfigDir != "" {
		if err := s.applyOutbound(cfg, s.snapshot()[idx].Outbound); err != nil {
			return err
		}
	} else if err := s.runXKeen(context.Background(), "-start", false); err != nil {
		return err
	}
	cfg.Enabled = true
	return s.store.SaveConfig(cfg)
}

// Disable выключает прокси (xkeen -stop).
func (s *XKeen) Disable() error {
	if err := s.runXKeen(context.Background(), "-stop", false); err != nil {
		return err
	}
	cfg, err := s.store.LoadConfig()
	if err != nil {
		return err
	}
	cfg.Enabled = false
	return s.store.SaveConfig(cfg)
}

// Restart перезапускает xkeen.
func (s *XKeen) Restart() error {
	return s.runXKeen(context.Background(), "-restart", true)
}

// applyOutbound пишет 04_outbounds.json и перезапускает ядро.
func (s *XKeen) applyOutbound(cfg model.Config, outbound model.Outbound) error {
	if err := xray.WriteOutbounds(cfg.ConfigDir, outbound); err != nil {
		return err
	}
	return s.runXKeen(context.Background(), "-restart", true)
}

// runXKeen выполняет `xkeen <arg>` с проверкой кода возврата (по требованию).
func (s *XKeen) runXKeen(ctx context.Context, arg string, check bool) error {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()

	logger.Info("xkeen " + arg)
	out, err := xray.Run(ctx, xray.Xkeen(), arg)
	if err != nil {
		if !check {
			logger.Warn("xkeen " + arg + ": " + err.Error())
			return nil
		}
		detail := strings.TrimSpace(string(out))
		if len(detail) > 300 {
			detail = detail[len(detail)-300:]
		}
		logger.Warn("xkeen " + arg + ": ошибка — " + err.Error() + " " + detail)
		return fmt.Errorf("xkeen %s: %v %s", arg, err, detail)
	}
	logger.Info("xkeen " + arg + ": ok")
	return nil
}

// ------------------------- состояние ------------------------------------

// State возвращает состояние панели для UI.
func (s *XKeen) State() (model.State, error) {
	cfg, err := s.store.LoadConfig()
	if err != nil {
		return model.State{}, err
	}
	return model.State{
		Version:   version.App,
		Xray:      version.Xray,
		XrayWarn:  s.xrayWarning(),
		ConfigDir: cfg.ConfigDir,
		Source:    cfg.Source,
		Nodes:     s.snapshot(),
		Active:    s.actualActive(cfg),
		Auto:      cfg.Auto,
		Interval:  cfg.Interval,
		Enabled:   cfg.Enabled,
		Running:   xray.IsRunning(context.Background()),
		Warming:   s.warming.Load(),
	}, nil
}

// xrayWarning возвращает предупреждение, если установленное ядро не совпадает
// с поддерживаемой версией. Результат кэшируется на час.
func (s *XKeen) xrayWarning() string {
	s.verMu.Lock()
	defer s.verMu.Unlock()
	if s.verAt.IsZero() || time.Since(s.verAt) > time.Hour {
		s.verRaw, s.verMatch = xray.Detect(context.Background())
		s.verAt = time.Now()
	}
	switch {
	case s.verMatch:
		return ""
	case s.verRaw == "":
		return "не удалось определить версию Xray (ожидается " + version.Xray + ")"
	default:
		return "ядро Xray " + s.verRaw + " не совпадает с ожидаемой " + version.Xray + " — возможна несовместимость"
	}
}

// actualActive — реально применённый узел по 04_outbounds.json, а не по кэшу.
func (s *XKeen) actualActive(cfg model.Config) string {
	if cfg.ConfigDir == "" {
		return cfg.Active
	}
	data, err := os.ReadFile(filepath.Join(cfg.ConfigDir, "04_outbounds.json"))
	if err != nil {
		return cfg.Active
	}
	var payload model.OutboundsCfg
	if err := json.Unmarshal(data, &payload); err != nil {
		return cfg.Active
	}
	for _, ob := range payload.Outbounds {
		if ob.Tag() != model.ProxyTag {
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
func (s *XKeen) AutoTick() {
	cfg, err := s.store.LoadConfig()
	if err != nil || !cfg.Auto || !cfg.Enabled || cfg.ConfigDir == "" {
		return
	}
	nodes := s.snapshot()
	if len(nodes) == 0 {
		return
	}
	idx := indexByKey(nodes, s.actualActive(cfg))
	if idx < 0 {
		s.WarmUp()
		s.switchToBest(cfg)
		return
	}

	_ = s.probeExitIP(&nodes[idx])
	s.setNodes(nodes)

	alive := nodes[idx].ExitPing != nil
	s.checks.Add(model.CheckEntry{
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

	logger.Warn("авто-тик: активный узел " + nodes[idx].Name + " мёртв — полный прогрев")
	s.WarmUp()
	s.switchToBest(cfg)
}

// autoDelay возвращает паузу до следующего тика.
func (s *XKeen) autoDelay() time.Duration {
	cfg, _ := s.store.LoadConfig()
	return time.Duration(max(cfg.Interval, model.MinInterval)) * time.Second
}

// switchToBest выбирает лучший живой узел, применяет его и пишет в журнал
// проверок смену хоста с кандидатами.
func (s *XKeen) switchToBest(cfg model.Config) {
	candidates := s.livingCandidates()
	if len(candidates) == 0 {
		s.checks.Add(model.CheckEntry{Time: time.Now(), Kind: "switch", Error: "нет живых узлов"})
		return
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return intPtrVal(candidates[i].ExitPing) < intPtrVal(candidates[j].ExitPing)
	})
	best := candidates[0]

	cs := make([]model.Candidate, 0, len(candidates))
	for _, n := range candidates {
		cs = append(cs, model.Candidate{Name: n.Name, Host: n.Host, IP: n.IP, Ping: n.Ping, Exit: n.ExitPing})
	}

	if best.Key == s.actualActive(cfg) {
		logger.Info("авто: лучший уже активен, переключение не нужно")
		return
	}
	if err := s.applyOutbound(cfg, best.Outbound); err != nil {
		s.checks.Add(model.CheckEntry{Time: time.Now(), Kind: "switch", Candidates: cs, Chosen: best.Name, Error: err.Error()})
		return
	}
	cfg.Active = best.Key
	_ = s.store.SaveConfig(cfg)

	s.checks.Add(model.CheckEntry{
		Time:       time.Now(),
		Kind:       "switch",
		Node:       best.Name,
		Host:       best.Host,
		Candidates: cs,
		Chosen:     best.Name,
	})
	logger.Info("авто-переключение: " + best.Name)
}

// livingCandidates возвращает живые узлы, пригодные для переключения
// (сначала не-Россия, затем все живые).
func (s *XKeen) livingCandidates() []model.Node {
	alive := func(n model.Node) bool { return n.ExitPing != nil }

	var foreign []model.Node
	var all []model.Node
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
func (s *XKeen) Checks() []model.CheckEntry {
	return s.checks.List()
}

// Warmups возвращает журнал прогревов.
func (s *XKeen) Warmups() []model.WarmupEntry {
	return s.warmups.List()
}

// ------------------------- вспомогательные ------------------------------

// extractLinksForCache возвращает vless-ссылки для кэша подписки.
func extractLinksForCache(raw string) []string {
	return convert.Links(raw)
}
