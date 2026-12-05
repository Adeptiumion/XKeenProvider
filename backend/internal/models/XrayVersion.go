package models

import "regexp"

// XrayVersion — версия ядра Xray и матрица его возможностей.
type XrayVersion struct {
	Major int
	Minor int
	Patch int
	// Raw — исходная строка версии для логов и UI.
	Raw string
	// Reality — ядро умеет Reality.
	Reality bool
	// Vision — ядро умеет поток xtls-rprx-vision.
	Vision bool
	// XHttp — ядро знает транспорт xhttp (иначе splithttp).
	XHttp bool
	// AllowInsecure — схема ещё принимает allowInsecure.
	AllowInsecure bool
	// CertPinning — ядро знает pinnedPeerCertSha256 / verifyPeerCertByName.
	CertPinning bool
}

// atLeast сравнивает версию с порогом major.minor.
func (x XrayVersion) atLeast(major, minor int) bool {
	if x.Major != major {
		return x.Major > major
	}
	return x.Minor >= minor
}

// String возвращает исходную строку версии.
func (x XrayVersion) String() string {
	return x.Raw
}

// NewXrayVersion строит XrayVersion с матрицей возможностей по порогам.
func NewXrayVersion(major, minor, patch int, raw string) XrayVersion {
	v := XrayVersion{Major: major, Minor: minor, Patch: patch, Raw: raw}
	v.Reality = v.atLeast(1, 8)
	v.Vision = v.atLeast(1, 7)
	v.XHttp = v.atLeast(25, 0)
	v.AllowInsecure = !v.atLeast(26, 0)
	v.CertPinning = v.atLeast(26, 0)
	return v
}

// ModernXrayVersion возвращает «современное» ядро. Используется, когда
// версию определить не удалось — считаем ядро актуальным (как в Python-версии).
func ModernXrayVersion() XrayVersion {
	return NewXrayVersion(99, 0, 0, "unknown")
}

// versionRe — разбор строки вида "Xray 26.6.27 (...)".
var versionRe = regexp.MustCompile(`Xray\s+(\d+)\.(\d+)\.(\d+)`)

// ParseXrayVersion разбирает вывод команды `xray -version`.
func ParseXrayVersion(output string) (XrayVersion, bool) {
	m := versionRe.FindStringSubmatch(output)
	if m == nil {
		return XrayVersion{}, false
	}
	raw := m[1] + "." + m[2] + "." + m[3]
	return NewXrayVersion(atoi(m[1]), atoi(m[2]), atoi(m[3]), raw), true
}
