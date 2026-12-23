//go:build !windows

package main

func openCar() (Link, error) {
	return nil, say("الاتصال بجهاز RLink يشتغل على Windows فقط. جرّب السيارة الوهمية.", "RLink works on Windows only. Try the demo car.")
}
