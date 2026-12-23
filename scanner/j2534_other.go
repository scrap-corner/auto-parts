//go:build !windows

package main

import "errors"

func openCar() (Link, error) {
	return nil, errors.New("الاتصال بجهاز RLink يشتغل على Windows فقط. جرّب السيارة الوهمية.")
}
