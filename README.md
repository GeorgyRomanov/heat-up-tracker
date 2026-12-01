<p align="center"><img src="app/icon.png" width="96" alt="Heat Up"></p>

<h1 align="center">Heat Up</h1>

<p align="center">Трекер привычек для Windows · Habit tracker for Windows</p>

<p align="center"><a href="../../releases/latest/download/HeatUp-Setup.exe"><b>⬇ Скачать установщик · Download for Windows</b></a></p>

![Heat Up](docs/app.png)

## Что внутри

- **Привычки на каждый день** — один и тот же список, его нужно только отмечать. Чем больше отмечено, тем «горячее» цвет: от синего к оранжевому.
- **Daily tasks** — простые задачи на день, в статистику не идут. Остаются такими, какими ты их оставил.
- **Четыре режима:** день, неделя, месяц и год с тепловой картой.
- **Серии и комплименты:** текущая и лучшая серия, конфетти и комплимент, когда закрыты все привычки.
- **Два языка:** English и русский.
- **Всё хранится на твоём компьютере**, в `%APPDATA%\Heat Up`. Аккаунт и интернет не нужны.

## Установка

1. Скачай [HeatUp-Setup.exe](../../releases/latest/download/HeatUp-Setup.exe).
2. Запусти его, выбери папку и нажми **Install**. Права администратора не нужны.
3. Если Windows покажет окно SmartScreen, нажми «Подробнее» → «Выполнить в любом случае». Установщик не подписан цифровой подписью, поэтому Windows его не узнаёт.

Нужна Windows 10 или 11 с компонентом Microsoft Edge WebView2 (в Windows 11 он есть всегда). Удаляется через «Параметры → Приложения»; привычки при этом остаются на компьютере.

<p align="center">
<img src="docs/installer-1.png" width="32%" alt="Installer">
<img src="docs/installer-2.png" width="32%" alt="Installing">
<img src="docs/installer-3.png" width="32%" alt="Done">
</p>

## Сборка из исходников

Нужны Go 1.24+ и Python 3 с Pillow. Собирается на любой ОС:

```sh
sh windows/build.sh
```

Получится `windows/dist/HeatUp-Setup.exe`. Один и тот же файл работает как установщик, само приложение (`Heat Up.exe`) и деинсталлятор (`--uninstall`).

| Папка | Что там |
|---|---|
| `app/` | Само приложение: одна HTML-страница (`src.html`) и списки комплиментов |
| `windows/` | Оболочка для Windows на Go без сторонних зависимостей: окно без рамки, WebView2, установщик (`setup_src.html`) |
| `docs/` | Скриншоты для README |
