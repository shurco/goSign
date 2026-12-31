# Происхождение редактора шаблонов

Подготовлено 2026-12-31 (задачи 2B-0 и 2B-11; раздел 7 добавлен в задачах R0 и R2). Пути `goSign-clean/…` лежат рядом с репозиторием и в git не входят.

## 1. Кто писал спецификацию

План фазы 2B написал агент Claude, который читал старый редактор goSign и не открывал код DocuSeal (так записано в разделе 0 плана 2B). Копию для исполнителя в `editor-brief/` составил второй агент, Claude Sonnet 5.6, который готовил чистую комнату. Он читал старый редактор и старую страницу подписания goSign, код DocuSeal не открывал. В старых файлах goSign он видел комментарии с упоминанием DocuSeal и три подсказки, совпадающие с DocuSeal по аудиту кода.

Что изменено по сравнению с планом: убраны упоминания старого кода и DocuSeal, переписано словами поведения то, что на них ссылалось, добавлены правила работы и описание компонентов `lib/ui`. Раздел «Ответы сервера» взят из отчёта исполнителя серверной задачи 2B-1: там только поведение.

Макеты делал агент, который видел старый редактор. Исполнитель получает только снимки, без HTML. Перед двумя снимками в макете правили текст на странице: подсказку пустого списка полей заменили пометкой «напишите свой», потому что она повторяла по смыслу старую подсказку, а на картинке `43-picked-G1` сделали видимой надпись белой кнопки.

Заключения юриста на момент подготовки нет: владелец решил начинать без него (2026-12-31).

## 2. Исполнитель

- Модель: Claude Sonnet 5.6 (`claude-sonnet-5-6`), новая сессия в `goSign-clean/editor/`.
- Сеанс: 2026-12-31, с 12:53:20 до 13:25:17 UTC. Около 13:12 контекст кончился, и сессия продолжила по своему же краткому пересказу.
- Команда запуска: `claude --model claude-sonnet-5-6 --setting-sources project,local --strict-mcp-config --settings ../executor-settings.json --add-dir ../editor-brief --permission-mode auto`.
- Задание передал координатор через оркестрацию Orca: служебное вступление с командами связи и текст задания. Оба целиком есть в первом сообщении журнала.

Текст задания:

```
Ты исполнитель редактора. Рабочий каталог: /Users/shurco/Work/Projects/_startups_/goSign-clean/editor (копия репозитория без истории). Папка брифа: /Users/shurco/Work/Projects/_startups_/goSign-clean/editor-brief.
Сначала прочитай rules.md, затем specification.md, contract.md, lib-ui.md и картинки screens/ из папки брифа. Не выходи за пределы копии и папки брифа.
Выполни задачи 2B-2 … 2B-10 по rules.md. Результат: коммиты в копии и report.md в папке брифа.
```

Модель та же, что у подготовившего копию. Независимость держится на том, что между сессиями передаётся только содержимое `editor/`, `editor-brief/` и ответы из раздела 5. Модель могла видеть открытый код DocuSeal при обучении, и новая сессия этого не исключает.

## 3. Чистая копия

- Коммит: `543e70a75ecfd7c731d8fa462805935031dd2ceb`.
- Дерево: `2cf78b5ea04d6988c6841a7c4030b177f1c3a197`.
- В копии один коммит, удалённого репозитория и reflog нет. Файл `.git/shallow` помнит только номер родительского коммита, самих объектов истории в копии нет.
- Список файлов (1016): `provenance-editor-files.txt`, sha256 `bda7dcda0feb0e273292db9a1a34588e601505562b0bb5d3168431aeb5f07de4`.
- Проверено при подготовке: удалённых файлов в копии нет, `.superpowers` и `graphify-out` нет; поиск слова DocuSeal, трёх старых подсказок и путей удалённых файлов ничего не находит; совпадения по голым именам есть только с одноимёнными файлами `lib/ui` и кабинета (`Button.svelte`, `Field.svelte` и подобные).
- Коммиты исполнителя: `021344a`…`534a09d`, двенадцать. Отчёт `goSign-clean/editor-brief/report.md`, sha256 `31da072ecc80b2ab6de49a6ae88a2dde392ea6ba699ed02d55d1b0f46e583991`.
- Журнал сеанса с командами: `goSign-clean/transcripts/editor/052f944a-e614-464f-baad-9396d4bace2c.jsonl`, sha256 `bf6fc30426e147d5ea7fc670c0226973267b0807dd92e4f17cfeb3cb229c8b91`.

Копия не мешает технически открыть основной репозиторий: он лежит на той же машине, и запрет записан только в спецификации. Журнал проверен при переносе поиском путей в вызовах инструментов и командах. Обращений за пределы копии и брифа к файлам проекта не найдено: вне них только снимки экрана во временном каталоге самой сессии и запуск Chromium. Поиск видит абсолютные пути и пути от домашнего каталога, поэтому он не заменяет чтения журнала.

## 4. Хеши того, что получил исполнитель

| Файл | sha256 |
|---|---|
| `editor-brief/rules.md` | `06e08103d73758c21d4bf9de9f248e66740aa68860224b1276f6a0adc5eb66a4` |
| `editor-brief/specification.md` | `96c414e31bd9cc4b3ad66c19c77a4d619f4afb1b1e453fd16d5d45d4f0446813` |
| `editor-brief/contract.md` | `6607ba58f30b343837f60c9da7168ed24d25b69be497aed499e08fc7457c1a0b` |
| `editor-brief/lib-ui.md` | `7defe5a62b9d8bc60b04b1760ca6b932d361504fa369246ef338d148020066b9` |
| `editor-brief/screens/01-editor-1440-selected-field.png` | `de023bdd9f3e309306acfa5334712d327bd66e4cb6b0d4c424b3d187e6959f0f` |
| `editor-brief/screens/02-editor-1440-nothing-selected.png` | `5004fd769c7fa0cd4be675716d53b6c87c3fda93fbd85c68def308c016c68623` |
| `editor-brief/screens/03-editor-1440-menu-field-type.png` | `961c4d4b3390e0d0407fca33858ca43749a0f698a09464fa671081c1cab3ea52` |
| `editor-brief/screens/04-editor-1440-menu-who-fills.png` | `7904e83336bba011787804bec9e50311453085f9b73c7546740d46c7270d392e` |
| `editor-brief/screens/05-editor-1440-settings-text.png` | `789e0950a6aa47f18dc635b8b66ccda4449184e47ffa5f941c0be460275ed14f` |
| `editor-brief/screens/06-editor-1440-settings-text-look.png` | `7933edfbf44ba4101fbf0bd0c4e3191a0dab0cdfe875a77aeb5427a361f7b4e2` |
| `editor-brief/screens/07-editor-1440-settings-conditions.png` | `81f705a10217b1cbe6b8e5151cbfbcea8bdb110477eabafe22a6130eada07224` |
| `editor-brief/screens/08-editor-1440-settings-hint-for-signer.png` | `445fa73586b656873d392c87ab0036f6f96effdc9dab81c6970821b0f166f12c` |
| `editor-brief/screens/09-editor-1440-settings-places.png` | `412aebf2ca8b32b3738af5f22177b3cbfe13a694373ff81ac14b6fc5216e65ca` |
| `editor-brief/screens/10-editor-1440-settings-text-own-pattern.png` | `c58dab39488dbd06a22bfb704e12fb8dd48c07b5c38a714bf682b46d6ad41991` |
| `editor-brief/screens/11-editor-1440-settings-text-length.png` | `43053f269b8003891a396a707b52f978936995556bf7e93acaf7098905b02158` |
| `editor-brief/screens/12-editor-1440-settings-number.png` | `4a6f85b3ace0dde9dfab9e89a728f78ac7dbe983fed14a6fc01b8189ac7472f8` |
| `editor-brief/screens/13-editor-1440-settings-date.png` | `309e0e6413358f0a393cf849bff4101e26d6e72a9c240c12a0039f197d98ed2f` |
| `editor-brief/screens/14-editor-1440-settings-signature.png` | `9df43601bcd3c7296be458c3cb1c7eb69870df51182dad7165e1e449e51e856c` |
| `editor-brief/screens/15-editor-1440-settings-checkbox.png` | `ddb44a7da69818b00002301e39a5b48c613928b50766673f2fd6a37c256fc741` |
| `editor-brief/screens/16-editor-1440-settings-radio.png` | `629777f61fe9dc033b765a12c6c1d24b7063ef45c5a1cc19773c538c40c6f487` |
| `editor-brief/screens/17-editor-1440-settings-multiple.png` | `8943d8366e3155e741347e59f8734a66a814ed3817ebd7beb0d5140175e0881f` |
| `editor-brief/screens/18-editor-1440-settings-cells.png` | `1301c2c8557db9fa4df002c278f20865633842a3e73b116100f6e57ecc283812` |
| `editor-brief/screens/19-editor-1440-settings-stamp.png` | `2a46f8d56776c0b1908f78d81bd62a30b4be8d077ab0469a31ba96228ba26002` |
| `editor-brief/screens/20-editor-1440-settings-select.png` | `cb3429d5350537b68eddc1d0c912444ed86b9883d2515ee5c05786312e473296` |
| `editor-brief/screens/21-editor-1440-type-chosen-bar.png` | `3a43bd1b088846bb98bbc62f7612ac7e0bf8834e4c17e420c358f2b11a25b466` |
| `editor-brief/screens/22-editor-1440-fields-on-page.png` | `6923a0ed68efbb264ac3ff5a31e059b3eaf9c9fa461e5b47cd9e0774123e4495` |
| `editor-brief/screens/23-editor-1440-second-page.png` | `99ec1532546ed5edd4b668976f04fdeabe88515cbaf3f54e02e3e5fa7a2672e5` |
| `editor-brief/screens/24-editor-1440-five-signers-empty-list.png` | `e8480ba3efca274569465ff1712750b570c630f699eceb1c5cb2252f4df73345` |
| `editor-brief/screens/25-editor-1440-page-deleted-undo.png` | `ee6a8e05644e64e025802be05973fb5c2c6afda0fdaf830d9c56d059635ddf43` |
| `editor-brief/screens/26-editor-1440-thumbnail-buttons.png` | `7aaaec8753b902d49980e1d96d3de0acac6e6adc1ea7323e0888ba7683f219d5` |
| `editor-brief/screens/30-editor-960-selected-field.png` | `346f12fc9e83496c4ecc8ce12ec6e8e3f91107780c051bef587b90657b9dce0e` |
| `editor-brief/screens/31-editor-960-nothing-selected.png` | `ad5cdf9357078a6e99ff35ecafc12e2b741a3041d3547d6c613573b946e507a3` |
| `editor-brief/screens/32-editor-960-menu-field-type.png` | `40d2ee59d7d436d4a92d1b7c970a5f09fcbcc62ff402ed4311baee6f5a9adf4b` |
| `editor-brief/screens/33-editor-960-settings-text.png` | `3ca48afa08f1b5ef07bd521e027ed363ed09b3e977bf9ddc2b7704f86463035a` |
| `editor-brief/screens/34-editor-960-settings-conditions.png` | `1c327f9d60b1a1f50400ad734c3768ac22bae2142aba7c43cd4f685ef37635ee` |
| `editor-brief/screens/35-editor-960-type-chosen-bar.png` | `5d4cc6990dfa4cb9cd0395ceaf7465aa0418b8da6745f6f79d739ecb06788f38` |
| `editor-brief/screens/36-editor-960-empty-list.png` | `63e3a6b16938ac133655ecc40e6f2ca66f4196c359bdb99329b667ca6706e996` |
| `editor-brief/screens/40-picked-D1.png` | `e9e59a0f67f5d4dfd59736b78a3c5cb6afbe803aaf67871addcc649b1103c832` |
| `editor-brief/screens/41-picked-E1.png` | `6938a576837865e3967036e4c30af7ee7cd53a36cd17969f14e7c408fbe2063a` |
| `editor-brief/screens/42-picked-F2.png` | `99609c2b4eea4bd0021a644039a42ba0746864ff27100347aef84d3aa33a392c` |
| `editor-brief/screens/43-picked-G1.png` | `20da31bf88102ffb779633352d95baff50e97f8cfc835cc0dfcd9c9c148c0ce5` |

Строка `rules.md` добавлена при переносе. Все хеши таблицы пересчитаны 2026-12-31 после сеанса и совпали, файлы брифа изменялись последний раз до начала сеанса.

## 5. Вопросы исполнителя и ответы

Вопрос был один, 2026-12-31 12:57:45 UTC:

> Какая точная форма ответа сервера, которую читает редактор? (1) GET /v1/templates/:id: всё ли лежит в data, и есть ли там name, content, revision, documents. (2) documents[]: точные ключи JSON элемента и картинки страницы (я предполагаю id, preview_images[] с url, thumb_url, metadata.width, metadata.height). (3) POST /v1/templates/:id/pages: тоже data.pages, data.documents, data.warnings? (4) Отправить из редактора веду на /submissions?template=<id>, как из списка шаблонов.

Ответ координатора, словами:

> (1) Ответ GET и POST /v1/templates: {success, message: "template", data: {...}}. В data есть id, name, category, is_favorite, folder_id, slug, settings, created_at, documents, content, revision, и warnings после импорта. Ключи schema, fields, submitters тоже есть, это старая форма той же content: редактору их не читать.
> (2) data.documents[]: {id, metadata: {pdf: {...}}, preview_images: [{id, filename, url, thumb_url, metadata: {width, height}}], created_at}. url и thumb_url действуют один-два часа. documents[].id равен content.pages[].file_id.
> (3) POST /v1/templates/:id/pages: {success, message: "pages", data: {pages: [{id, file_id, name, sha256}], documents: [как в (2)], warnings?}}.
> (4) Да, /submissions?template=<id>.

## Перенос в репозиторий

Перенос (задача 2B-11) делал агент, который читал старый редактор. Подготовительный коммит `543e70a` не переносился. Из словарей взят только раздел `layout`, файлы исполнителя взяты как есть. Старые страницы редактора и просмотра удалены в тех же коммитах, где появились новые маршруты.

После переноса этот агент изменил в коде исполнителя отдельными коммитами:

- `ConditionRow.svelte`: подпись оператора читается двумя ключами вместо составного, иначе тест словарей не находил бы эти ключи; убрано предупреждение о том, что даты не сравниваются, вместе с его строкой в словарях;
- `rules.ts`: функция `greater` сравнивает даты вида `YYYY-MM-DD` как дни, как теперь и сервер;
- `commands/fields.ts`: место с `cells: 0` при смене типа на «Клетки» получает число клеток по умолчанию; тест добавлен в `settings.spec.ts`;
- `types/TextSettings.svelte`: к пяти форматам даты добавлены ещё пять, которые предлагал старый редактор и печатает сервер. Это шаблоны дат, а не код; порядок в списке свой.

## 6. Результат построчного сравнения

### Со старым редактором goSign

Сравнивались `lib/editor` и две новые страницы маршрутов (95 файлов, 5093 значимых строк) со старыми страницами редактора и просмотра, `lib/components/template`, шестью файлами `lib/components/field`, `constants.ts`, `template-fields.ts` и `composables/ui.svelte.ts` в состоянии коммита `cc70f6f` (15 файлов, 3729 значимых строк).

Значимая строка: любая, кроме пустых, комментариев, строк из одних скобок и знаков и служебных вроде `</div>`, `{/if}`, `</script>`. Пробелы по краям и повторы пробелов не учитывались. Совпадением считались четыре и больше таких строк подряд. Проходов два: по точному тексту и по маске, где имена, строки и числа заменены одним значком, чтобы найти переименованные копии. Способ из аудита кода не использовался: отчёт аудита не открывали, чтобы не увидеть в нём код DocuSeal.

Точный проход дал два совпадения, оба в таблице значков по типу поля:

| Новый код | Старый код | Строк |
|---|---|---|
| `editor/types/icons.ts:5-8` | `components/field/constants.ts:24-27` | 4 |
| `editor/types/icons.ts:10-17` | `components/field/constants.ts:29-36` | 8 |

Это не приём Svelte: совпадают данные, 13 значков из 14 (отличается значок даты). Старого файла в копии исполнителя не было, но в ней остались все 48 SVG из `lib/assets/svg`, в том числе выбранные старым редактором, и имя файла значка прямо называет его смысл. Порядок типов совпадает с порядком в `internal/docform`, который в копии был. Оценка переносящего агента: совпадение объясняется набором значков и не выглядит списыванием кода. Решает юрист. Если совпадение мешает, значки заменяются без изменения остального кода.

Проход по маске дал 39 совпадений. Все, кроме таблицы значков, это одинаковая форма разных строк: импорты, списки строк, объекты, объявления `Props` и атрибуты. Текст в них разный, поэтому переноса кода в них нет.

| Новый код | Старый код | Строк | Что это |
|---|---|---|---|
| `editor/CommonSettings.svelte:3-6` | `routes/(app)/(old)/templates/[id]/edit/+page.svelte:6-9` | 4 | строки `import` |
| `editor/CommonSettings.svelte:4-7` | `components/field/ConditionBuilder.svelte:3-6` | 4 | строки `import` |
| `editor/EditorBar.svelte:3-6` | `routes/(main)/templates/[id]/view/+page.svelte:3-6` | 4 | строки `import` |
| `editor/FieldBox.svelte:8-12` | `components/field/Field.svelte:13-17` | 4 | объявление `Props` |
| `editor/FieldSettings.svelte:19-22` | `routes/(app)/(old)/templates/[id]/edit/+page.svelte:6-9` | 4 | строки `import` |
| `editor/FieldSettings.svelte:64-67` | `routes/(app)/(old)/templates/[id]/edit/+page.svelte:1151-1154` | 4 | атрибуты разметки по одному в строке |
| `editor/GroupSettings.svelte:3-6` | `components/field/Submitter.svelte:2-5` | 4 | строки `import` |
| `editor/PageRail.svelte:3-6` | `components/field/Submitter.svelte:2-5` | 4 | строки `import` |
| `editor/PageRail.svelte:30-33` | `routes/(app)/(old)/templates/[id]/edit/+page.svelte:939-942` | 4 | атрибуты разметки по одному в строке |
| `editor/PhoneNotice.svelte:3-6` | `components/field/Submitter.svelte:2-5` | 4 | строки `import` |
| `editor/SettingsPanel.svelte:7-11` | `components/field/Type.svelte:7-10` | 4 | объявление `Props` |
| `editor/TemplateEditor.svelte:3-6` | `routes/(main)/templates/[id]/view/+page.svelte:7-10` | 4 | строки `import` |
| `editor/TemplateEditor.svelte:4-11` | `routes/(app)/(old)/templates/[id]/edit/+page.svelte:4-11` | 8 | строки `import` |
| `editor/TemplateEditor.svelte:14-17` | `components/field/ConditionBuilder.svelte:3-6` | 4 | строки `import` |
| `editor/TemplateEditor.svelte:19-24` | `components/field/Field.svelte:5-10` | 6 | строки `import` |
| `editor/TemplateEditor.svelte:20-25` | `routes/(app)/(old)/templates/[id]/edit/+page.svelte:7-12` | 6 | строки `import` |
| `editor/TemplateEditor.svelte:21-26` | `routes/(app)/(old)/templates/[id]/edit/+page.svelte:7-12` | 6 | строки `import` |
| `editor/TemplateEditor.svelte:22-27` | `routes/(app)/(old)/templates/[id]/edit/+page.svelte:7-12` | 6 | строки `import` |
| `editor/TemplateEditor.svelte:25-28` | `components/field/ConditionBuilder.svelte:3-6` | 4 | строки `import` |
| `editor/TemplateEditor.svelte:30-35` | `routes/(app)/(old)/templates/[id]/edit/+page.svelte:4-9` | 6 | строки `import` |
| `editor/TemplateEditor.svelte:33-36` | `components/field/ConditionBuilder.svelte:3-6` | 4 | строки `import` |
| `editor/TemplateScreen.svelte:4-7` | `routes/(app)/(old)/templates/[id]/edit/+page.svelte:3-6` | 4 | строки `import` |
| `editor/TemplateScreen.svelte:5-8` | `routes/(app)/(old)/templates/[id]/edit/+page.svelte:3-6` | 4 | строки `import` |
| `editor/TemplateView.svelte:3-7` | `routes/(app)/(old)/templates/[id]/edit/+page.svelte:4-8` | 5 | строки `import` |
| `editor/TemplateView.svelte:14-17` | `routes/(app)/(old)/templates/[id]/edit/+page.svelte:5-8` | 4 | строки `import` |
| `editor/TryRules.svelte:3-6` | `routes/(main)/templates/[id]/view/+page.svelte:3-6` | 4 | строки `import` |
| `editor/checks.ts:7-13` | `components/field/constants.ts:14-20` | 7 | объект из строк |
| `editor/commands/fields.ts:101-104` | `components/template/Page.svelte:130-133` | 4 | объект вида `a: b.c` |
| `editor/form.ts:12-20` | `components/field/Field.svelte:80-88` | 9 | список строк в столбик |
| `editor/form.ts:16-25` | `components/field/Field.svelte:80-89` | 10 | список строк в столбик |
| `editor/form.ts:42-49` | `components/field/Field.svelte:82-89` | 8 | список строк в столбик |
| `editor/placing.svelte.test.ts:2-5` | `routes/(app)/(old)/templates/[id]/edit/+page.svelte:3-6` | 4 | строки `import` |
| `editor/placing.ts:7-12` | `components/template/Area.svelte:31-36` | 6 | перечень имён внутри фигурных скобок |
| `editor/pointer.svelte.test.ts:2-5` | `routes/(app)/(old)/templates/[id]/edit/+page.svelte:3-6` | 4 | строки `import` |
| `editor/types/ChoiceSettings.svelte:3-6` | `components/field/Submitter.svelte:2-5` | 4 | строки `import` |
| `editor/types/LookSettings.svelte:25-28` | `components/field/Field.svelte:663-666` | 4 | атрибуты разметки по одному в строке |
| `editor/types/OptionList.svelte:3-6` | `routes/(app)/(old)/templates/[id]/edit/+page.svelte:5-8` | 4 | строки `import` |
| `editor/types/icons.ts:5-18` | `components/field/constants.ts:7-20` | 14 | форма объекта: строки «ключ: строка» |
| `editor/types/icons.ts:23-28` | `components/field/constants.ts:15-20` | 6 | форма объекта: шесть пар «ключ: строка» |

Отдельно сверены две вещи, которых построчное сравнение не видит. Размеры нового поля заданы в новом коде своей таблицей долей страницы, а не прежними делениями ширины страницы; совпадают только ширины инициалов (0,1) и картинки (0,2). Среди текстов раздела `layout` нет ни одного из трёх и более слов, совпадающего с текстом, который показывал старый редактор.

### С DocuSeal

Не проводилось. Код DocuSeal этот агент не открывал: сравнение делает человек или агент, которого назначит юрист. До этого пункт «юрист просмотрел отчёт» из приёмки 2B-11 не выполнен.

## 7. Круг возврата функций (задачи R0 и R2)

Дата 2026-12-31. Владелец решил вернуть всё, что пользователь мог делать в прежнем редакторе.

### Задание

Файл `goSign-clean/editor-brief/restore.md` написал агент Claude Sonnet 5.6, готовивший этот круг. Он читал старый и новый код goSign, код DocuSeal не открывал. В старых файлах goSign он видел комментарии с упоминанием DocuSeal. Функции описаны словами поведения, без кода и старых имён.

- sha256 `restore.md`: `e468d4556344f8e9daa683e1aa82e97da5ed42329992b85dd39696e406df0d08`.

### Чистая копия

- Коммит копии `editor/` перед запуском исполнителя: `0893484a49da80e61a556ed9234d48cb7dc3b0e6`.
- Дерево: `9838f47a2ea678784a5fc9f2ca9ed9019df17c33`.

Этот коммит переносит в копию код из ветки `feat/phase-2b-editor`. В нём есть правки агентов, которые переносили работу исполнителя в ветку и видели старый код, то есть это не код исполнителя чистой комнаты. Старых файлов он не добавляет. После коммита проверено: удалённых при подготовке путей в копии нет, их прежних версий нет и среди объектов git, поиск DocuSeal и трёх старых подсказок по всем коммитам пуст, `.superpowers` и `graphify-out` нет, `.git` один, удалённого репозитория нет, коммитов из истории основного репозитория нет.

### Исполнитель

- Модель: Claude Sonnet 5.6 (`claude-sonnet-5-6`), новая сессия в `goSign-clean/editor/`.
- Сеанс: 2026-12-31, с 13:57:47 до 14:12:02 UTC, без сжатия контекста.
- Задание передал координатор через оркестрацию Orca. Текст задания:

```
Ты исполнитель, задача: вернуть потерянные функции (редактор). Рабочий каталог: /Users/shurco/Work/Projects/_startups_/goSign-clean/editor (копия репозитория без истории). Папка брифа: /Users/shurco/Work/Projects/_startups_/goSign-clean/editor-brief.
Сначала прочитай rules.md, раздел 0 specification.md и restore.md из папки брифа. Не выходи за пределы копии и папки брифа. Код редактор уже есть в копии, дополни его всеми функциями из restore.md, один коммит на функцию или на близкую группу, по rules.md. Отчёт напиши в report-restore.md в папке брифа.
```

- Коммиты исполнителя: `96caa3c`…`4cd6e67`, двенадцать. Отчёт `goSign-clean/editor-brief/report-restore.md`, sha256 `b3873b72287ef13c5e062f53659a11f289b7d7af7103b1b2bbbc45ac53975607`.
- Журнал сеанса: `goSign-clean/transcripts/editor/4a536708-b183-49a7-a16d-00f2fd198a17.jsonl`, sha256 `ba3aeedf806110eeb7019b02f8eb507685dbc8b4062e43631bf7d46a7e082aa5`.
- Вопросов координатору исполнитель не задавал.

Журнал проверен при переносе поиском путей в вызовах инструментов. Путей за пределами `editor/` и `editor-brief/` не найдено. Поиск видит абсолютные пути и пути от домашнего каталога, поэтому он не заменяет чтения журнала.

### Перенос в репозиторий

Перенос (задача R2) делал агент Claude Sonnet 5.6. Двенадцать коммитов перенесены по одному. Из словарей взят только раздел `layout`, остальные файлы после переноса совпадают с копией исполнителя.

Затем этот агент сверил поведение с сервером и изменил двумя отдельными коммитами:

- `print.ts`: сумма ровно посередине между копейками округляется к чётной цифре, как в `pkg/pdf/overlay/format.go`; значение, которое сервер хранит числом, показывается без экспоненты; тесты добавлены в `print.spec.ts`;
- `internal/signing/send.go`: документ без страниц не отправляется. Редактор теперь позволяет убрать последнюю страницу, а такой документ нельзя было бы запечатать.

Обе правки сделаны по коду сервера.

### Построчное сравнение со старым редактором goSign

Способ и набор старых файлов те же, что в разделе 6, коммит `cc70f6f`. Сравнивались 43 изменённых в этом круге файла из `web/private/src` без словарей (3184 значимые строки на момент сравнения) с 15 старыми файлами (3766 значимых строк; правила отбора строк повторены заново, поэтому счёт немного отличается от раздела 6). В список попали только совпадения, в которых есть хотя бы одна строка, добавленная или изменённая в этом круге.

Точный проход совпадений не дал. Дополнительный точный проход по всем 264 файлам `.ts` и `.svelte` старого `web/private/src` дал один повтор из четырёх строк CSS (кнопка 44×44 без отступов и рамки): `editor/PhoneCross.svelte` и `components/templates/TemplateCreate.svelte`, `TemplatePanel.svelte`. Это обычная запись размера кнопки.

Проход по маске дал только совпадения формы:

| Новый код | Старый код | Строк | Что это | Суждение |
|---|---|---|---|---|
| `editor/print.ts:42-54` | списки строк в `composables/ui.svelte.ts`, `components/field/Field.svelte`, `constants.ts`, `components/template/Area.svelte`, `Page.svelte`, `Document.svelte` | от 4 до 10 | названия месяцев в столбик против других списков строк | приём |
| `editor/FieldBox.svelte:7-12` | `templates/[id]/edit/+page.svelte:3-6`, `components/field/Field.svelte:13-17` | 4 | строки `import` и начало `Props` | приём |
| `editor/ValueInput.svelte:3-7` | `templates/[id]/edit/+page.svelte:3-6` | 4 | строки `import` | приём |
| `editor/ValueInput.svelte:116-120` | `templates/[id]/edit/+page.svelte:1220-1226` | 4 | свойства CSS подписи | приём |
| `editor/commands/factory.ts:4-7` | `components/template/Area.svelte:31-34` | 4 | имена внутри фигурных скобок | приём |
| тесты `cells`, `inline`, `phone`, `pointer`, `unplaced`, строки со 2 по 8 | `templates/[id]/edit/+page.svelte:3-6` | 4 | строки `import` | приём |

Оценка переносящего агента: переноса кода нет. Для проверки совпадений он открыл несколько строк трёх старых файлов после того, как правки были сделаны.

Сравнение с DocuSeal и в этом круге не проводилось.
