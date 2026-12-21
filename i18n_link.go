package main

// strings of the phone link: ru, uk, en
func init() {
	for k, v := range map[string][3]string{
		"a.phone":        {"продолжить на телефоне", "продовжити на телефоні", "continue on the phone"},
		"s.act.link":     {"Привязать телефон (QR-код)", "Прив'язати телефон (QR-код)", "Link phone (QR code)"},
		"s.act.unlink":   {"Отвязать телефон", "Відв'язати телефон", "Unlink the phone"},
		"link.title":     {"ПРИВЯЗКА ТЕЛЕФОНА", "ПРИВ'ЯЗКА ТЕЛЕФОНУ", "LINK PHONE"},
		"link.scan":      {"Открой BlankCloud на телефоне → «Подключить ПК» и наведи камеру на код", "Відкрий BlankCloud на телефоні → «Підключити ПК» і наведи камеру на код", "Open BlankCloud on the phone → \"Connect PC\" and point the camera at the code"},
		"link.sameNet":   {"телефон и компьютер должны быть в одной сети Wi-Fi", "телефон і комп'ютер мають бути в одній мережі Wi-Fi", "the phone and the computer must be on the same Wi-Fi network"},
		"link.apk":       {"приложение (APK):", "застосунок (APK):", "the app (APK):"},
		"link.code":      {"код для ввода вручную:", "код для введення вручну:", "code to type by hand:"},
		"link.fw":        {"не подключается? открой порт в файрволе:", "не підключається? відкрий порт у файрволі:", "does not connect? open the port in the firewall:"},
		"link.fwWin":     {"не подключается? разреши BlankCloud в брандмауэре Windows (частные сети)", "не підключається? дозволь BlankCloud у брандмауері Windows (приватні мережі)", "does not connect? allow BlankCloud in the Windows firewall (private networks)"},
		"link.fwMac":     {"не подключается? разреши BlankCloud входящие соединения в настройках сети macOS", "не підключається? дозволь BlankCloud вхідні з'єднання в налаштуваннях мережі macOS", "does not connect? allow incoming connections for BlankCloud in the macOS network settings"},
		"link.close":     {"%s — крупный QR-код в отдельном окне · другая клавиша — закрыть", "%s — великий QR-код в окремому вікні · інша клавіша — закрити", "%s — a big QR code in its own window · any other key closes"},
		"link.small":     {"QR-код не помещается: увеличь окно или нажми O", "QR-код не вміщується: збільш вікно або натисни O", "the QR code does not fit: enlarge the window or press O"},
		"link.qrError":   {"не удалось открыть картинку: введи код вручную", "не вдалося відкрити картинку: введи код вручну", "could not open the picture: type the code by hand"},
		"link.one":       {"привязан один телефон; новый заменит его: %s", "прив'язано один телефон; новий замінить його: %s", "one phone is linked; a new one replaces it: %s"},
		"link.paired":    {"телефон привязан: %s", "телефон прив'язано: %s", "phone linked: %s"},
		"link.unlinked":  {"телефон отвязан", "телефон відв'язано", "phone unlinked"},
		"link.noPhone":   {"телефон не привязан: Настройки → Привязать телефон", "телефон не прив'язано: Налаштування → Прив'язати телефон", "no phone linked: Settings → Link phone"},
		"link.localNo":   {"файл с этого компьютера на телефон не передать", "файл із цього комп'ютера на телефон не передати", "a file of this computer cannot be handed over to the phone"},
		"link.gotList":   {"плейлист с телефона: %s (%d)", "плейлист із телефону: %s (%d)", "playlist from the phone: %s (%d)"},
		"link.nothing":   {"нечего передавать: ничего не играет", "нічого передавати: нічого не грає", "nothing to hand over: nothing is playing"},
		"link.sent":      {"трек передан на телефон: %s", "трек передано на телефон: %s", "track handed over to the phone: %s"},
		"link.waiting":   {"телефон не на связи — трек подхватится, когда откроешь приложение (%s)", "телефон не на зв'язку — трек підхопиться, коли відкриєш застосунок (%s)", "phone is offline — the track is picked up when you open the app (%s)"},
		"link.fromPhone": {"С телефона", "З телефону", "From the phone"},
		"link.portErr":   {"не удалось открыть порт для телефона", "не вдалося відкрити порт для телефону", "could not open a port for the phone"},
		"link.noNet":     {"нет сети: компьютер не подключён к Wi-Fi / LAN", "немає мережі: комп'ютер не підключено до Wi-Fi / LAN", "no network: the computer is not on Wi-Fi / LAN"},
	} {
		tr[k] = v
	}
}
