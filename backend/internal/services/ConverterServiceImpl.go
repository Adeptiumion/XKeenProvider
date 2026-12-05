package services

import (
	"context"
	"fmt"
	"sort"

	"xkeen-provider/internal/components"
	"xkeen-provider/internal/models"
	"xkeen-provider/pkg/interfaces"
)

// ConverterServiceImpl — конвертация подписок и одиночных ссылок в узлы.
type ConverterServiceImpl struct {
	detector interfaces.XrayVersionDetectorService
	subConv  interfaces.SubscriptionConverter
	tag      string
}

// NewConverterService создаёт конвертер с внедрёнными зависимостями.
func NewConverterService(
	detector interfaces.XrayVersionDetectorService,
	subConv interfaces.SubscriptionConverter,
	tag string,
) *ConverterServiceImpl {
	return &ConverterServiceImpl{detector: detector, subConv: subConv, tag: tag}
}

// ConvertSubscription разбирает сырой текст подписки в узлы, адаптированные
// под установленную версию Xray.
func (s *ConverterServiceImpl) ConvertSubscription(ctx context.Context, raw string) ([]models.Node, error) {
	version, _ := s.detector.Detect(ctx)

	// JSON-конфиг панели разбирается напрямую.
	if nodes, ok := components.ParseJSONSubscription(raw, s.tag); ok {
		result := s.finalizeAll(nodes, version)
		if len(result) == 0 {
			return nil, fmt.Errorf("ничего не разобралось")
		}
		return result, nil
	}

	links, err := s.subConv.Extract(ctx, raw)
	if err != nil {
		return nil, err
	}

	conv := s.converterFor(version)
	nodes := make([]models.Node, 0, len(links))
	for _, link := range links {
		node, err := conv.Convert(ctx, link)
		if err != nil {
			continue // битая ссылка — пропускаем
		}
		nodes = append(nodes, s.finalize(node, version))
	}
	if len(nodes) == 0 {
		return nil, fmt.Errorf("ничего не разобралось")
	}
	return dedupeNodes(nodes), nil
}

// ConvertLink конвертирует одну vless/trojan-ссылку в узел.
func (s *ConverterServiceImpl) ConvertLink(ctx context.Context, link string) (models.Node, error) {
	version, _ := s.detector.Detect(ctx)
	node, err := s.converterFor(version).Convert(ctx, link)
	if err != nil {
		return models.Node{}, err
	}
	return s.finalize(node, version), nil
}

// converterFor выбирает VlessConverter по версии ядра.
func (s *ConverterServiceImpl) converterFor(v models.XrayVersion) interfaces.VlessConverter {
	if v.CertPinning {
		return components.NewXray26VlessConverter(s.tag)
	}
	if v.XHttp {
		return components.NewXray25VlessConverter(s.tag)
	}
	return components.NewXray18VlessConverter(s.tag)
}

// finalize чистит имя, извлекает страну и адаптирует outbound под ядро.
func (s *ConverterServiceImpl) finalize(node models.Node, version models.XrayVersion) models.Node {
	node.Country, node.Name = models.SplitFlag(node.Name)
	node.Outbound, node.Problem = models.AdaptOutbound(node.Outbound, version)
	return node
}

// finalizeAll прогоняет все узлы через finalize и дедуплицирует.
func (s *ConverterServiceImpl) finalizeAll(nodes []models.Node, version models.XrayVersion) []models.Node {
	out := make([]models.Node, 0, len(nodes))
	for _, node := range nodes {
		out = append(out, s.finalize(node, version))
	}
	return dedupeNodes(out)
}

// dedupeNodes убирает дубли host:port; Reality имеет приоритет.
func dedupeNodes(nodes []models.Node) []models.Node {
	sort.SliceStable(nodes, func(i, j int) bool {
		return nodes[i].IsReality() && !nodes[j].IsReality()
	})
	seen := make(map[string]bool)
	out := make([]models.Node, 0, len(nodes))
	for _, node := range nodes {
		if seen[node.Key] {
			continue
		}
		seen[node.Key] = true
		out = append(out, node)
	}
	return out
}
