package service

import (
	"strconv"

	"xkeen-provider/internal/model"
)

// itoa — строковое представление int.
func itoa(v int) string {
	return strconv.Itoa(v)
}

// errString возвращает текст ошибки или пустую строку для nil.
func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// indexByKey находит индекс узла по ключу; -1, если не найден.
func indexByKey(nodes []model.Node, key string) int {
	for i := range nodes {
		if nodes[i].Key == key {
			return i
		}
	}
	return -1
}

// intPtrVal возвращает значение int из указателя (0 для nil).
func intPtrVal(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}
