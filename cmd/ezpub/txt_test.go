package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTXTRecovery(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{"H26-paired", "A<nav></nav>B", "A\nB"},
		{"H26-self-closing", "A<nav/>B", "A\nB"},
		{"H4", "<html><head><title>T</title><meta charset=utf-8><p>A</p><p>B</p></html>", "A\nB"},
		{"H24", "<html><head><title>T</title><h1>A</h1><p>B</p></html>", "A\nB"},
		{"H5", "<head><template>x</head><body><p>Real</p>", "Real"},
		{"H6", "<p>Before</p><template><nav>x</template><p>After</p>", "Before\nAfter"},
		{"H7", "<p>Before</p><nav><template>x</nav><p>After</p>", "Before\nAfter"},
		{"H20", "<h:body><h:p>A</h:p><h:script>if(a<b){}</h:script><h:p>B</h:p></h:body>", "A\nB"},
		{"H21", `<h:html xmlns:h="http://www.w3.org/1999/xhtml"><h:body><h:p>A</h:p><h:script type="text/javascript">if(a<b){}</h:script><h:p>B</h:p></h:body></h:html>`, "A\nB"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkTXT(t, map[string]string{"chapter.xhtml": tc.source}, tc.want)
		})
	}
}

func TestTXTBody(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"edges", "<br/><br/>A<br/><br/>B<br/><br/>", "A\n\nB"},
		{"script", "A<script>if (a<b && x < 2) log('<p>');</script><p>B</p>", "A\nB"},
		{"html", "<P>A<br>B<img alt=Cat><p>C", "A\nBCat\nC"},
		{"template", "A<template><p>hidden</p></template><script/>B", "AB"},
		{"nav", "<nav><a>Contents</a></nav>", ""},
		{"preLines", "<br/><pre>\n  A\n\nB\n\n</pre><br/>", "\n  A\n\nB\n\n"},
		{"table", "<table><tr><th>A</th><td>B</td></tr></table>", "A\nB"},
		{"namespace", `<img xmlns:x="urn:test" x:alt="wrong" alt="right"/>`, "right"},
		{"details", "A<details><summary>Title</summary>Body</details>B", "A\nTitle\nBody\nB"},
		{"blank", "<p>A</p><p><br/></p><p>B</p>", "A\n\nB"},
		{"breaks", "<p>A<br/><br/>B</p><pre>  C\n\tD</pre>", "A\n\nB\n  C\n\tD"},
		{"inline", "Hello <em>world</em>  <b>again</b>! 甲<span>乙</span>", "Hello world again! 甲乙"},
		{"blocks", "A<section><h5>B</h5><ul><li>C</li><li>D</li></ul></section>E<br/>F", "A\nB\nC\nD\nE\nF"},
		{"pre", "<pre>  A\n\t B  </pre>", "  A\n\t B  "},
		{"alt", `see <img alt="A &amp; B"/> now<img alt=""/>`, "see A & B now"},
		{"empty", `<p> &#160; </p><img src="x"/>`, ""},
		{"hidden", "<script>bad</script><style>bad</style>", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkTXT(t, map[string]string{"chapter.xhtml": "<html><body>" + tc.body + "</body></html>"}, tc.want)
		})
	}
}

func TestTXTNavOnly(t *testing.T) {
	checkTXT(t, map[string]string{"nav.html": "<html><body>Contents</body></html>"}, "")
	checkTXT(t, map[string]string{
		"META-INF/container.xml": `<container><rootfiles><rootfile full-path="book.opf"/></rootfiles></container>`,
		"book.opf":               `<package><manifest><item id="n" href="text/contents.xhtml" media-type="application/xhtml+xml" properties="nav"/></manifest><spine><itemref idref="n"/></spine></package>`,
		"text/contents.xhtml":    "<html><body>Contents</body></html>",
	}, "")
}

func TestTXTLooseHTML(t *testing.T) {
	checkTXT(t, map[string]string{"chapter.htm": "<html><head><title>Ignore</title></head><p>A<script>if(x<y){}</script><p>B"}, "A\nB")
}

func checkTXT(t *testing.T, files map[string]string, expected string) {
	t.Helper()
	dir := t.TempDir()
	input, output := filepath.Join(dir, "book.epub"), filepath.Join(dir, "book.txt")
	f, err := os.Create(input)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for name, data := range files {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(output, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	err = runTXT([]string{input})
	got, readErr := os.ReadFile(output)
	if readErr != nil {
		t.Fatal(readErr)
	}
	want := expected + "\n\n"
	if expected == "" {
		want = "original"
	}
	if (err != nil) != (expected == "") || string(got) != want {
		t.Fatalf("err=%v got %q want %q", err, got, want)
	}
	if expected == "" {
		if err := os.Remove(output); err != nil {
			t.Fatal(err)
		}
		if runTXT([]string{input}) == nil {
			t.Fatal("empty input succeeded")
		}
		if _, err := os.Stat(output); !os.IsNotExist(err) {
			t.Fatalf("expected missing output, got %v", err)
		}
	}
}

func TestTXTScriptBoundary(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"cdata", "<script>//<![CDATA[\nfoo();\n//]]></script><p>First</p>\n<p>Second</p>", "First\nSecond"},
		{"legacy", "<script><!--\nvar x=1;\n//--></script><p>First</p>\n<p>Second</p>", "First\nSecond"},
		{"plainAfterComment", "<script>//]]></script>\nReal", "Real"},
		{"lineEnd", "<script>//]]></script>\n<p>Real</p>", "Real"},
		{"blockEnd", "<script>/* comment </script><p>Real</p>", "Real"},
		{"regex", "<script>var r = /'/;</script><p>It's Chapter 1</p><script>var y=1;</script><p>Chapter 2</p>", "It's Chapter 1\nChapter 2"},
		{"regexReturn", "Before<script>function f(){return /'/;}</script><p>After</p>", "Before\nAfter"},
		{"regexStatement", "Before<script>a=1; /'/.test(s);</script><p>After</p>", "Before\nAfter"},
		{"regexReturnComment", "Before<h:script>function f(){return /*ok*/ /'/;}</h:script><p>After</p>", "Before\nAfter"},
		{"division", "Before<script>a=1; x = a / 2;</script><p>After</p>", "Before\nAfter"},
		{"divisionIdentifier", "Before<script>x = myreturn / 2;</script><p>After</p>", "Before\nAfter"},
		{"divisionProperty", "Before<script>x = obj.return / 2;</script><p>After</p>", "Before\nAfter"},
		{"regexMissingEnd", "Before<script>a=1; /'/.test(s);<p>After</p>", ""},
		{"regexSingle", "<script>var r = /'/;</script><p>Real</p>", "Real"},
		{"compare", "A<script>var x = (a)\n<p && b > c; secret();</script><p>Real</p>", "A\nReal"},
		{"compareOpen", "A<script>var x = (a)\n<p && b > c; secret();<p>Real</p>", "A\nReal"},
		{"longTag", `A<script>x();<p class="` + strings.Repeat("a", 4086) + `">First; <p>Second</p>`, ""},
		{"longNext", `A<script>x();<p class="` + strings.Repeat("a", 4086) + `">First</p><script>y()</script><p>Second</p>`, ""},
		{"longEnd", "A<script>x();</script" + strings.Repeat(" ", 4096) + "><p>First</p><script>y()</script><p>Second</p>", ""},
		{"laterScript", "A<script>x();<p>B</p><script>secret()</script><p>C</p>", "A\nB\nC"},
		{"quotedClose", `A<h:script>let s="</h:script>";secret();<p>B</p>`, "A\nB"},
		{"noSemicolon", "A<script>if(a<b)log(1)\n<p>B</p>", "A\nB"},
		{"longRecovery", "A<script>" + strings.Repeat("x", 1<<20) + ";<p>B</p>", "A\nB"},
		{"templateLiteral", "A<script>let t=`</script><p>fake</p>`;secret();<p>B</p>", ""},
		{"multiple", "A<script>x()</script>B<h:script>y()</h:script>C", "ABC"},
		{"splitFake", "A<script>let s='" + strings.Repeat("x", 65518) + "<p>fake</p>';\n<pre>  B</pre>", "A\n  B"},
		{"bare", "A<script>if(a<b){x();}<p>B</p>", "A\nB"},
		{"prefix", `A<h:script>let x="<p>fake</p>";if(a<b)log(x);<h:p>B</h:p>`, "A\nB"},
		{"comment", "A<script>/* <p>fake</p> */ x(); // <p>bad</p>\n<p>B</p>", "A\nB"},
		{"head", "<head><script>x();</head><body>B</body>", "B"},
		{"ambiguous", "A<script>if(a<b) secret()", ""},
		{"fake", `A<h:script>log("<p>fake</p>");`, ""},
		{"openString", "A<script>let s='<p>fake</p>", ""},
		{"closed", `A<script>let s="<p>fake</p>";</script>B`, "AB"},
		{"split", "A<h:script>" + strings.Repeat("x", 65520) + "</h:script><pre>  甲\n\t乙  </pre><br/><br/><img alt='丙'/>", "A\n  甲\n\t乙  \n\n\n丙"},
		{"tokenLimit", "A<p>" + strings.Repeat("x", 17<<20) + "</p>", ""},
		{"large", "A<script>" + strings.Repeat("x", 9<<20) + "</script>B", "AB"},
	} {
		t.Run(tc.name, func(t *testing.T) { checkTXT(t, map[string]string{"a.xhtml": tc.src}, tc.want) })
	}
}
