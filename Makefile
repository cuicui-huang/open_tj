.PHONY: setup dev dev-android test android-test build package android android-release android-sign build-all release icon

setup:
	bash scripts/setup.sh

dev:
	go tool mygo dev

dev-android:
	bash scripts/android-dev.sh

test:
	bash scripts/test.sh

android-test:
	bash scripts/android-test.sh

build:
	bash scripts/build.sh

package:
	bash scripts/package.sh

android:
	bash scripts/android.sh debug

android-release:
	bash scripts/android.sh release

android-sign:
	bash scripts/android-sign.sh

build-all:
	bash scripts/build-all.sh

release:
	bash scripts/release.sh

icon:
	bash scripts/icon.sh
