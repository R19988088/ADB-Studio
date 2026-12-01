package adb

import "testing"

func TestParseMDNSServices(t *testing.T) {
	out := "List of discovered mdns services\n" +
		"adb-2f4eb0ad-bZUWJU\t_adb-tls-connect._tcp\t192.168.2.170:40285\n" +
		"adb-2f4eb0ad-bZUWJU (2)\t_adb-tls-connect._tcp\t192.168.2.170:33875\n" +
		"adb-pair\t_adb-tls-pairing._tcp\t192.168.2.170:37123\n"
	list := parseMDNSServices(out)
	if len(list) != 3 {
		t.Fatalf("得到 %d 条服务，想要 3 条：%+v", len(list), list)
	}
	if list[0].Name != "adb-2f4eb0ad-bZUWJU" || list[0].Port != 40285 {
		t.Fatalf("第一条不对：%+v", list[0])
	}
	if list[1].Name != "adb-2f4eb0ad-bZUWJU (2)" || list[1].Port != 33875 {
		t.Fatalf("带 (2) 的服务名被切坏了：%+v", list[1])
	}
	if !list[1].ConnectPort() || list[1].PairPort() {
		t.Fatalf("第二条应该是连接端口：%+v", list[1])
	}
	if !list[2].PairPort() || list[2].ConnectPort() {
		t.Fatalf("第三条应该是配对端口：%+v", list[2])
	}
}

func TestParseMDNSServicesSpaces(t *testing.T) {
	// 有些平台/脚本回显时把 TAB 换成了空格。
	out := "adb-2f4eb0ad-bZUWJU (2) _adb-tls-connect._tcp 192.168.2.170:33875\n"
	list := parseMDNSServices(out)
	if len(list) != 1 {
		t.Fatalf("得到 %d 条服务，想要 1 条", len(list))
	}
	if list[0].Name != "adb-2f4eb0ad-bZUWJU (2)" || list[0].Port != 33875 {
		t.Fatalf("解析不对：%+v", list[0])
	}
}
