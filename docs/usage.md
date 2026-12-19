# ezPub 命令列使用手冊

[回到使用說明](../README.md)

以下範例在 PowerShell 執行，先將變數設為實際解壓位置：

```powershell
$ezpub = "C:\path\to\ezpub-0.4.3-windows-amd64.exe"
& $ezpub version
& $ezpub gui .\novel.txt
& $ezpub gui -config .\config.xml .\novel.txt
```

## 建書與書籍資料


```powershell
& $ezpub build .\examples\sample.txt -o .\examples\sample.epub
```

使用舊 EasyPub 設定檔：

```powershell
& $ezpub build novel.txt -o novel.epub -config C:\PortableApps\easypub\config.xml
```

若未指定 `-title` / `-author`，且檔名符合 `書名 - 作者.txt`，ezPub 會自動拆出書名與作者。

常用選項（附加於 `build input.txt -o output.epub` 後，範例路徑需換成實際檔案）：

```powershell
-title "書名"
-author "作者"
-translator "譯者"
-cover cover.jpg
-css custom.css
-font font.ttf
-image illustration.jpg
-image-list images.tsv
-scan-images .\images
-chapter-regex "^\s*第[一二三四五六七八九十]+章.*"
-split-count 10
-split-length 12000
-publisher "出版社"
-description "簡介"
-subject "小說"
-series "系列名稱"
-series-index 1
-date "2026-06-20"
-isbn "978..."
-identifier "urn:uuid:..."
-rights "All rights reserved"
-subset-fonts
-encoding auto
-vertical
```

文字編碼可用 `-encoding` 指定；目前支援 `auto`、`utf-8`、`gbk`、`gb18030`、
`big5`、`cp950`、`big5hkscs`、`utf-16le`、`utf-16be`。若舊 TXT 是 Big5 /
CP950，建議明確使用 `-encoding big5` 或 `-encoding cp950`，避免被自動流程當成
GB18030 解碼。

若 EasyPub 設定 `RecentOptions.savecss=1`，ezPub 會把 `-css` 指定的內容保存到 `setting/custom.css`，之後未指定 `-css` 時自動讀回；不會寫入原 EasyPub 目錄。

使用 `-css style.css -css-mode 2` 完整替換預設 CSS 時，自訂的內文與標題字型設定會保留，不以自動選用的字型覆蓋。搭配 `-font` 時仍會嵌入字型資源及附加字型宣告；CSS 中的資源路徑須對應包內檔名。

`-css-mode 1` 將自訂CSS附加於內建CSS之後；`2` 以非空白自訂CSS完整替換，空白內容仍沿用內建CSS。模式 `0` 原則上忽略自訂CSS，但明確指定 `-css` 檔案時，建書入口會將模式0改為附加模式；要完整替換請明確傳入2，不能只選檔案就假定已替換。

內建 CSS 與嵌入字型依選取順序連結：第一個字型用於內文，第二個用於章節標題、目錄標題及文字封面標題；只有一個字型時，標題沿用內文字型。命令列可重複指定 `-font body.otf -font heading.ttf`；GUI 的字型選檔支援多選，欄位以分號分隔，可調整先後順序。附加自訂 CSS 時，自訂規則優先；完整替換時完全採用自訂規則。子集化保留原檔名，所以 `../fonts/body.otf` 等自訂字型路徑仍然有效。

### 自訂CSS如何引用嵌入字型

工具以選取字型的完整檔名（含副檔名）建立 `@font-face` 家族名稱，例如選取 `body.otf`、`heading.ttf`，便使用相同名稱，並分別引用 `../fonts/body.otf`、`../fonts/heading.ttf`。子集化亦保留檔名。不同目錄的字型若同名（不分大小寫），會停止建書並提示先改名，避免打包成重複資源。完整替換模式保留自己的選擇器，需指定實際字型：

```css
body { font-family: "body.otf", serif; }
h1, h2, h3, h4, h5, h6, .booktitle, .bookauthor, .titletoc, .title {
  font-family: "heading.ttf", "body.otf", serif;
}
```

舊自訂CSS若在 `font-family` 宣告中引用 `ezpub-font-1`／`ezpub-font-2`，建書時會依所選字型順序同步改為完整檔名；註解、其他屬性的字串及URL不改。若使用字型自己的家族名稱，就需自行撰寫相符的 `@font-face`，例如在包內 `styles/style.css` 以 `../fonts/body.otf` 引用檔案。嵌入成功不等於CSS已套用，應核對字型家族、相對路徑與正文實際使用的選擇器。ezPub沒有固定採用個人字型資料夾或CSS的全域預設。

## 章節處理

Windows GUI 的章節清單可雙擊編輯章名；按「確定」回填目前輸入的章名，未改名時保留原名，按「取消」不套用此次修改。完成清單調整後按「保存修改」套用章節表。

先匯出章節表：

```powershell
& $ezpub chapters novel.txt -o novel.chapters.tsv
```

TSV 欄位為：

```text
start_line	level	title	skip_heading
```

改完後套用：

```powershell
& $ezpub build novel.txt -o novel.epub -chapters novel.chapters.tsv
```

`skip_heading` 設為 `1` 時，該行只當章節標題，不放進正文；序章或手動切出的純內容段落可設為 `0`。

固定長度拆章：

```powershell
& $ezpub build novel.txt -o novel.epub -split-length 12000
```

相容 EasyPub 的「按長度均分 x 章」：

```powershell
& $ezpub build novel.txt -o novel.epub -split-count 10
```

如果 `config.xml` 中 `RecentOptions.splitmode` 是 `2`，ezPub 會讀取 `RecentOptions.splitcount` 作為均分章數。

未指定 `-o` 時，ezPub 會依 EasyPub 設定決定輸出位置：`AdvancedOptions.outputtosrc` 為 `1` 時輸出到來源檔同目錄，否則優先使用 `RecentOptions.outputfolder`。

## 插圖與字型

封面在包內預設使用 `images/cover.<副檔名>`；若與插圖同名，會改用未占用的 `cover-N.<副檔名>`，同步封面引用並保留插圖原名。

建立可編輯的插圖清單：

```powershell
& $ezpub images .\illustrations -o images.tsv
```

清單中的圖片檔名不可重複，因為 EPUB 內會歸位到同一個 `images/` 資料夾。刪除 TSV 中某一行就等同於從本次 EPUB 插圖清單移除該圖，不會刪除來源檔。

產生並複製可貼入 TXT 的 raw HTML 引用：

```powershell
& $ezpub images .\illustrations -copy-ref 001.jpg
```

引用格式會和 EasyPub 一致：

```html
##<div class="centeredimage"><img src="images/001.jpg" alt="001.jpg" class="attpic" /></div>
```

用系統預設圖片查看程式開啟圖片：

```powershell
& $ezpub images .\illustrations -open 001.jpg
```

建書時套用插圖清單：

```powershell
& $ezpub build novel.txt -o novel.epub -image-list images.tsv
```

若文字中使用 raw HTML 標記：

```text
##<img src="illustrations/001.jpg" alt="插圖"/>
```

可以掃描插圖目錄，ezPub 會依檔名或相對路徑把引用修正成 EPUB 內部路徑並加入資源：

```powershell
& $ezpub build novel.txt -o novel.epub -scan-images .\illustrations
```

release 版會在 `tools/pyftsubset.exe` 隨附 fontTools 的 `pyftsubset`。找到這個工具時，可在輸出前子集化內嵌字型：

```powershell
& $ezpub build novel.txt -o novel.epub -font .\font.ttf -subset-fonts
```

CLI明確指定 `-subset-tool` 時只檢查該路徑；不存在則子集化失敗，不再自動尋找。未指定時，依序找exe旁的 `tools/pyftsubset.exe`、`pyftsubset.exe`，再找目前工作目錄下的 `release/tools/pyftsubset.exe`、`release/pyftsubset.exe`、`tools/pyftsubset.exe`、`pyftsubset.exe`，最後才找PATH中的 `pyftsubset.exe`／`pyftsubset`。可手動指定：

```powershell
-subset-tool C:\path\pyftsubset.exe
```

EasyPub 的字型設定、GUI 子集化選項及 `setting/` 檔案，集中於 [設定相容性](configuration.md)。

## EPUB 轉 TXT

```powershell
& $ezpub txt novel.epub -o novel.txt
```

EPUB 轉 TXT 會優先依 `META-INF/container.xml` 找到 OPF，並按 OPF `spine` 閱讀順序抽出 `.xhtml`、`.html`、`.htm` 正文檔；若 EPUB 缺少可解析的 spine，才退回掃描一般 HTML/XHTML 文字檔。

`<pre>` 內保留換行、縮排與連續空格。其他行內連續的一般空白會合併成一個空格，段落、標題、清單項目與表格儲存格之間換行。圖片保留非空白的 `alt` 替代文字。空白章節會略過，整本無可抽取文字時會回報錯誤。

折疊區塊的摘要與內容分行輸出。一般正文忽略章節首尾的 `<br>`，保留內部連續換行及只含 `<br>` 的空段。若省略 `</head>` 和 `<body>`，遇到段落或標題等區塊會開始抽取正文。範本與導覽交錯時，外層結束標籤也會結束尚未閉合的內層。一般腳本與帶前綴的 `<h:script>` 均可含小於符號。

若缺少腳本結束標籤，程式會略過引號和註解內的假標籤，嘗試從敘述結束後的段落、標題、其他區塊或正文起點恢復抽取。推定的正文標籤須符合 XHTML 語法，屬性值須加引號。註解內仍可用對應的腳本結束標籤結束腳本。程式能辨識賦值、`return` 或分號後的常見正規表示式，避免其中的引號遮蔽腳本結尾。這套判斷只涵蓋部分 JavaScript 語法。遇到反引號字串或可能是除法或正規表示式的斜線時，必須有明確的腳本結束標籤。若出現 `unclosed <script>` 或帶前綴的同類錯誤，請在訊息指出的章節補齊對應的結束標籤後再試。失敗時不會建立或覆寫 TXT。

章節原文採串流讀取，腳本標籤判斷最多向前讀取 4 KiB。若疑似正文起點或腳本結束標籤超過這個範圍，請縮短標籤或補上明確的腳本結尾後再試。單一 HTML 標記或未被標記分隔的文字若達 16 MiB 緩衝上限，會停止並回報錯誤。抽出的文字仍會在記憶體中組合，所需空間隨輸出長度增加。

回退掃描也會排除 OPF 標為 `nav` 的文件。文內的 `<nav>`、腳本、樣式與範本會略過。`<nav/>` 與 `<nav></nav>` 前後的正文都會分行。只有導覽或沒有正文時，不會建立或覆寫 TXT。

## 驗證與失敗處理

建書後先確認輸出可開啟，再核對章節順序、目錄、書籍資料、圖片與字型。可用外部 EPUBCheck 驗證；工具尚未內建驗證器。無法偵測的章節應改用手動 TSV，編碼錯誤則先指定原稿編碼，不要在亂碼內容上繼續建書。
