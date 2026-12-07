package services

import (
	"context"
	"fmt"
	"sort"

	"xkeen-provider/internal/components/parser"
	"xkeen-provider/internal/models"
	"xkeen-provider/pkg/interfaces"
)

// ConverterServiceImpl — конвертация подписок и одиночных ссылок в узлы.
type ConverterServiceImpl struct {
	subConv   interfaces.SubscriptionConverter
	vlessConv interfaces.VlessConverter
	tag       string
}

// NewConverterService создаёт конвертер с внедрёнными зависимостями.
func NewConverterService(
	subConv interfaces.SubscriptionConverter,
	vlessConv interfaces.VlessConverter,
	tag string,
) *ConverterServiceImpl {
	return &ConverterServiceImpl{subConv: subConv, vlessConv: vlessConv, tag: tag}
}

// ConvertSubscription разбирает сырой текст подписки в узлы.
func (s *ConverterServiceImpl) ConvertSubscription(ctx context.Context, raw string) ([]models.Node, error) {
	// JSON-конфиг панели разбирается напрямую.
	if nodes, ok := parser.ParseJSONSubscription(raw, s.tag); ok {
		result := s.finalizeAll(nodes)
		if len(result) == 0 {
			return nil, fmt.Errorf("ничего не разобралось")
		}
		return result, nil
	}

	links, err := s.subConv.Extract(ctx, raw)
	if err != nil {
		return nil, err
	}
	nodes := make([]models.Node, 0, len(links))
	for _, link := range links {
		node, err := s.vlessConv.Convert(ctx, link)
		if err != nil {
			continue // битая ссылка — пропускаем
		}
		nodes = append(nodes, s.finalize(node))
	}
	if len(nodes) == 0 {
		return nil, fmt.Errorf("ничего не разобралось")
	}
	return dedupeNodes(nodes), nil
}

// ConvertLink конвертирует одну vless-ссылку в узел.
func (s *ConverterServiceImpl) ConvertLink(ctx context.Context, link string) (models.Node, error) {
	node, err := s.vlessConv.Convert(ctx, link)
	if err != nil {
		return models.Node{}, err
	}
	return s.finalize(node), nil
}

// finalize чистит имя узла и извлекает ISO-код страны.
func (s *ConverterServiceImpl) finalize(node models.Node) models.Node {
	node.Country, node.Name = parser.SplitFlag(node.Name)
	return node
}

// finalizeAll прогоняет все узлы через finalize и дедуплицирует.
func (s *ConverterServiceImpl) finalizeAll(nodes []models.Node) []models.Node {
	out := make([]models.Node, 0, len(nodes))
	for _, node := range nodes {
		out = append(out, s.finalize(node))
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
