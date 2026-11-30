APP := ntfy-desktop

.PHONY: run test build package-linux package-windows clean

run:
	go run ./cmd/$(APP)

test:
	go test ./...

build:
	go build -ldflags="-s -w" -o $(APP) ./cmd/$(APP)

# Needs the fyne CLI once: go install fyne.io/tools/cmd/fyne@latest
# Output (a .tar.xz with a desktop entry and install script) appears in cmd/$(APP)/.
package-linux:
	cd cmd/$(APP) && fyne package -os linux -release

# Run this on Windows, in an MSYS2 MinGW-w64 shell with gcc and go installed.
# Output (an .exe with the icon embedded) appears in cmd/$(APP)/.
package-windows:
	cd cmd/$(APP) && fyne package -os windows -release

clean:
	rm -f $(APP) cmd/$(APP)/*.tar.xz cmd/$(APP)/*.exe
