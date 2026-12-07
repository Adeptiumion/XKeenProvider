package convert

import (
	"fmt"
	"sort"

	"xkeen-provider/internal/model"
)

// ParseSubscription разбирает сырой текст подписки (JSON-массив конфигов,
// base64-список или plain-список vless-ссылок) в готовые узлы.
func ParseSubscription(raw, tag string) ([]model.Node, error) {
	if nodes, ok := parseJSONSubscription(raw, tag); ok {
		result := finalizeAll(nodes)
		if len(result) == 0 {
			return nil, fmt.Errorf("ничего не разобралось")
		}
		return result, nil
	}

	links, err := extractSubscription(raw)
	if err != nil {
		return nil, err
	}
	nodes := make([]model.Node, 0, len(links))
	for _, link := range links {
		node, err := ParseLink(link, tag)
		if err != nil {
			continue // битая ссылка — пропускаем
		}
		nodes = append(nodes, finalize(node))
	}
	if len(nodes) == 0 {
		return nil, fmt.Errorf("ничего не разобралось")
	}
	return dedupeNodes(nodes), nil
}

// finalize очищает имя узла и извлекает ISO-код страны.
func finalize(node model.Node) model.Node {
	node.Country, node.Name = splitFlag(node.Name)
	return node
}

// finalizeAll прогоняет все узлы через finalize и дедуплицирует.
func finalizeAll(nodes []model.Node) []model.Node {
	out := make([]model.Node, 0, len(nodes))
	for _, node := range nodes {
		out = append(out, finalize(node))
	}
	return dedupeNodes(out)
}

// dedupeNodes убирает дубли host:port; Reality имеет приоритет.
func dedupeNodes(nodes []model.Node) []model.Node {
	sort.SliceStable(nodes, func(i, j int) bool {
		return nodes[i].Outbound.IsReality() && !nodes[j].Outbound.IsReality()
	})
	seen := make(map[string]bool)
	out := make([]model.Node, 0, len(nodes))
	for _, node := range nodes {
		if seen[node.Key] {
			continue
		}
		seen[node.Key] = true
		out = append(out, node)
	}
	return out
}
