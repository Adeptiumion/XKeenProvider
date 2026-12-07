package utils

import "os"

// AppDir возвращает каталог приложения: значение XKPROVIDER_HOME, либо
// текущий рабочий каталог. В этом каталоге лежат config.json,
// subscription.json, users.json, secret.key и каталог frontend/.
func AppDir() string {
	if home := os.Getenv("XKPROVIDER_HOME"); home != "" {
		return home
	}
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return wd
}
