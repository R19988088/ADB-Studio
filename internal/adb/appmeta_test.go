package adb

import (
	"testing"
	"time"
)

func TestParseCheckinTimes(t *testing.T) {
	out := `vers,1
pkg,com.google.android.youtube,10567,1561317016,1795591601310,com.android.vending10124com.android.vending,0
pkg-splt,base,0
pkg-splt,config.zh,0
pkg-usr,0,IbsusLiavpiqha,0,com.android.vending,1731888681724,
pkg,com.android.settings,1000,36,1230768000000,?-1?,0
pkg-usr,0,IbsusLiavpiqha,0,?-1?,1230768000000,
pkg,com.didjdk.adbhelper,10287,17,1724120728400,com.miui.packageinstaller10134?,0
pkg-usr,0,IbsusLiavpiqha,0,com.miui.packageinstaller,1724120728400,
`
	got := parseCheckinTimes(out)

	yt := got["com.google.android.youtube"]
	if want := time.UnixMilli(1795591601310); !yt.last.Equal(want) {
		t.Errorf("youtube last = %v, want %v", yt.last, want)
	}
	if want := time.UnixMilli(1731888681724); !yt.first.Equal(want) {
		t.Errorf("youtube first = %v, want %v", yt.first, want)
	}
	if st := got["com.android.settings"]; !st.first.Equal(time.UnixMilli(1230768000000)) {
		t.Errorf("settings first = %v", st.first)
	}
	if dbg := got["com.didjdk.adbhelper"]; !dbg.first.Equal(time.UnixMilli(1724120728400)) {
		t.Errorf("adbhelper first = %v", dbg.first)
	}
}

func TestParsePackageDirs(t *testing.T) {
	out := `package:/data/app/~~6iT9NfwCDV5D2hqLzrWK6g==/com.google.android.youtube-Eod0IIXacXm7ml94k0JqGA==/base.apk=com.google.android.youtube
package:/system_ext/priv-app/Settings/Settings.apk=com.android.settings
garbage line
`
	got := parsePackageDirs(out)
	if want := "/data/app/~~6iT9NfwCDV5D2hqLzrWK6g==/com.google.android.youtube-Eod0IIXacXm7ml94k0JqGA=="; got["com.google.android.youtube"] != want {
		t.Errorf("youtube dir = %q, want %q", got["com.google.android.youtube"], want)
	}
	if got["com.android.settings"] != "/system_ext/priv-app/Settings" {
		t.Errorf("settings dir = %q", got["com.android.settings"])
	}
}

func TestParseDuSizes(t *testing.T) {
	out := `150675	/data/app/~~6iT9NfwCDV5D2hqLzrWK6g==/com.google.android.youtube-Eod0IIXacXm7ml94k0JqGA==
93456	/system_ext/priv-app/Settings
du: cannot access '/data/app/oat': Permission denied
`
	got := parseDuSizes(out)
	if got["/system_ext/priv-app/Settings"] != 93456 {
		t.Errorf("settings = %d", got["/system_ext/priv-app/Settings"])
	}
	if got["/data/app/~~6iT9NfwCDV5D2hqLzrWK6g==/com.google.android.youtube-Eod0IIXacXm7ml94k0JqGA=="] != 150675 {
		t.Errorf("youtube = %d", got["/data/app/~~6iT9NfwCDV5D2hqLzrWK6g==/com.google.android.youtube-Eod0IIXacXm7ml94k0JqGA=="])
	}
}

func TestHumanSize(t *testing.T) {
	cases := map[int64]string{
		0:       "",
		1024:    "1.0 MB",
		150675:  "147 MB",
		2 << 20: "2.0 GB",
	}
	for kb, want := range cases {
		if got := HumanSize(kb); got != want {
			t.Errorf("HumanSize(%d) = %q, want %q", kb, got, want)
		}
	}
}
