// Package all registers every plugin that ships with Bezel.
// Adding your own Go plugin? Put it under plugins/ and import it here.
package all

import (
	_ "gitlab.com/niharokz/bezel/plugins/backups"
	_ "gitlab.com/niharokz/bezel/plugins/exec"
	_ "gitlab.com/niharokz/bezel/plugins/file"
	_ "gitlab.com/niharokz/bezel/plugins/httpjson"
	_ "gitlab.com/niharokz/bezel/plugins/kronos"
	_ "gitlab.com/niharokz/bezel/plugins/live"
	_ "gitlab.com/niharokz/bezel/plugins/ollama"
	_ "gitlab.com/niharokz/bezel/plugins/quotes"
)
