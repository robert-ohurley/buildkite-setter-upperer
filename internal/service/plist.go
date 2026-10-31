package service

import "fmt"

const Label = "com.buildkite.buildkite-agent"

// Plist is upstream's templates/launchd.plist (boot-time, no GUI) with paths
// filled in and the config passed as a flag.
func Plist(user, binPath, cfgPath, logPath string) []byte {
	return []byte(fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
  <dict>
    <key>Label</key>
    <string>%[1]s</string>

    <key>UserName</key>
    <string>%[2]s</string>

    <key>ProgramArguments</key>
    <array>
      <string>%[3]s</string>
      <string>start</string>
      <string>--config</string>
      <string>%[4]s</string>
    </array>

    <key>KeepAlive</key>
    <dict>
      <key>SuccessfulExit</key>
      <false/>
    </dict>

    <key>RunAtLoad</key>
    <true/>

    <key>ProcessType</key>
    <string>Interactive</string>

    <key>SessionCreate</key>
    <true/>

    <key>ThrottleInterval</key>
    <integer>30</integer>

    <key>StandardOutPath</key>
    <string>%[5]s</string>

    <key>StandardErrorPath</key>
    <string>%[5]s</string>

    <key>EnvironmentVariables</key>
    <dict>
      <key>PATH</key>
      <string>/usr/bin:/bin:/usr/sbin:/sbin:/usr/local/bin:/opt/homebrew/bin</string>
    </dict>
  </dict>
</plist>
`, Label, user, binPath, cfgPath, logPath))
}
