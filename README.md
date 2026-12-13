<p align="right">
  <strong>Русский</strong> · <a href="README.en.md">English</a>
</p>

<p align="center">
  <img src="assets/icon.png" alt="" width="88" height="88" />
</p>

<h1 align="center">PawLink</h1>

<p align="center">
  <strong>VPN-клиент для Windows, Android и Android TV</strong><br />
  Добавьте подписку или ключ и подключитесь в одно нажатие.
</p>

<p align="center">
  <a href="../../releases/latest/download/PawLink-Windows-Setup.exe"><img src="assets/download-windows-ru.svg" alt="Скачать для Windows" width="330" height="64" /></a>
  <a href="../../releases/latest/download/PawLink-Android.apk"><img src="assets/download-android-ru.svg" alt="Скачать для Android" width="330" height="64" /></a>
  <br />
  <sub>Один APK для Android и Android TV · <a href="../../releases">Все релизы</a></sub>
</p>

<p align="center">
  <a href="assets/screenshots/preview-ru.png"><img src="assets/screenshots/preview-ru.png" alt="PawLink на Windows и Android, оценка качества, пинг серверов и экран правил" width="1600" /></a>
  <br />
  <sub>Интерфейс PawLink 3.0.0 · демонстрационные данные</sub>
</p>

## Быстрый старт

PawLink бесплатен. Подготовьте ссылку на подписку или ключ от VPN-провайдера. Можно использовать и свой сервер.

| Устройство | Как добавить подключение |
| --- | --- |
| Windows | Откройте **Добавить подключение** и вставьте ссылку или ключ. |
| Android | В разделе **Серверы** нажмите **Добавить подключение** или **+**. Можно также отсканировать QR-код или отправить ссылку в PawLink через «Поделиться». |
| Android TV | Установите APK для Android и [перенесите серверы с телефона](#android-tv). |

На главном экране выберите сервер и нажмите кнопку подключения.

## Возможности

- **Автоподбор и переподключение.** PawLink проверяет доступность серверов и может переключиться на другой узел при сбое.
- **Раздельная маршрутизация.** Выберите, какие сайты и приложения идут через VPN, а какие подключаются напрямую. Правила можно сохранять в отдельные профили.
- **VPN через звонок.** Гостевой транспорт VK Teams на базе WDTT-Plus. Импортируйте ссылку подключения или установите WDTT на свой VPS. Доступность зависит от сети.
- **Блокировка рекламы.** Включается в настройках одним переключателем.

## Android TV

Установите тот же APK и включите ТВ-режим. Крупные элементы рассчитаны на пульт. Чтобы перенести серверы, откройте «Обмен по сети» на телевизоре. На телефоне выберите «Обмен по сети» → «Отправить», затем отсканируйте QR-код с телевизора или введите восьмизначный код.

<p align="center">
  <a href="assets/screenshots/preview-tv-ru.png"><img src="assets/screenshots/preview-tv-ru.png" alt="ТВ-режим PawLink с боковым меню и крупной кнопкой подключения" width="1600" /></a>
</p>

## Частые вопросы

<details>
<summary><strong>Какие форматы поддерживаются?</strong></summary>

Ссылки на подписки, отдельные ключи, QR-коды и файлы Clash или WireGuard. Среди поддерживаемых протоколов — VLESS (включая REALITY), VMess, Trojan, Shadowsocks, Hysteria2, TUIC, WireGuard, AmneziaWG, SOCKS и HTTP.

</details>

<details>
<summary><strong>Как установить приложение, если система показывает предупреждение?</strong></summary>

В Windows SmartScreen откройте «Подробнее» → «Выполнить в любом случае». Для режима TUN нужны права администратора. На Android разрешите установку из источника, которым открыли APK.

</details>

<details>
<summary><strong>Что проверить, если VPN отключается в фоне на Android?</strong></summary>

Проверьте ограничения батареи для PawLink и настройки «Постоянный VPN» у других VPN-приложений.

</details>

<details>
<summary><strong>Как исключить приложение из VPN?</strong></summary>

Откройте «Правила» и выберите режим маршрутизации по приложениям. Даже при прямом маршруте отдельные приложения Android могут определять, что системный VPN активен.

</details>

<details>
<summary><strong>Что нужно для своего сервера «VPN через звонок»?</strong></summary>

VPS с Ubuntu 22.04 или 24.04, от 1 ядра и 512 МБ памяти, с доступом по SSH. PawLink устанавливает WDTT. Если сервер уже добавлен, переустановите старую службу через предупреждение в его карточке. Затем нажмите «Создать подключение» и введите название. Гостевой доступ VK Teams запрашивается автоматически.

</details>

---

<sub>«VPN через звонок» основан на <a href="https://github.com/Ivan4537/WDTT-Plus">WDTT-Plus</a> (GPLv3). Флаги в Windows — Twemoji Country Flags (CC BY 4.0). <a href="LICENSE">Лицензии</a>.</sub>
