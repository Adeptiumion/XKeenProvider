package utils

import "os"

// AtomicWriteFile записывает файл атомарно: сначала во временный .tmp,
// затем rename. Xray/xkeen никогда не прочитают полузаписанный JSON.
func AtomicWriteFile(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
