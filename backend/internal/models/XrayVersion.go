package models

import "regexp"

// SupportedXray — единственная поддерживаемая версия ядра Xray.
const SupportedXray = "26.6.27"

// XrayVersion — версия установленного ядра Xray.
type XrayVersion struct {
	// Raw — исходная строка версии, например "26.6.27".
	Raw string
}

// Supported сообщает, совпадает ли версия с поддерживаемой.
func (v XrayVersion) Supported() bool {
	return v.Raw == SupportedXray
}

// String возвращает исходную строку версии.
func (v XrayVersion) String() string {
	return v.Raw
}

// versionRe — разбор строки вида "Xray 26.6.27 (...)".
var versionRe = regexp.MustCompile(`Xray\s+(\d+)\.(\d+)\.(\d+)`)

// ParseXrayVersion разбирает вывод команды `xray -version`.
func ParseXrayVersion(output string) (XrayVersion, bool) {
	m := versionRe.FindStringSubmatch(output)
	if m == nil {
		return XrayVersion{}, false
	}
	return XrayVersion{Raw: m[1] + "." + m[2] + "." + m[3]}, true
}
