describe("string lib", function()
  it("string comparision", function()
    assert.True("alo" < "alo1")
    assert.True("" < "a")
    assert.True("alo\0alo" < "alo\0b")
    assert.True("alo\0alo\0\0" > "alo\0alo\0")
    assert.True("alo" < "alo\0")
    assert.True("alo\0" > "alo")
    assert.True("\0" < "\1")
    assert.True("\0\0" < "\0\1")
    assert.True("\1\0a\0a" <= "\1\0a\0a")
    assert.True(not ("\1\0a\0b" <= "\1\0a\0a"))
    assert.True("\0\0\0" < "\0\0\0\0")
    assert.True(not ("\0\0\0\0" < "\0\0\0"))
    assert.True("\0\0\0" <= "\0\0\0\0")
    assert.True(not ("\0\0\0\0" <= "\0\0\0"))
    assert.True("\0\0\0" <= "\0\0\0")
    assert.True("\0\0\0" >= "\0\0\0")
    assert.True(not ("\0\0b" < "\0\0a\0"))
  end)

  it("string sub", function()
    assert.Eq("234", string.sub("123456789", 2, 4))
    assert.Eq("789", string.sub("123456789", 7))
    assert.Eq("", string.sub("123456789", 7, 6))
    assert.Eq("7", string.sub("123456789", 7, 7))
    assert.Eq("", string.sub("123456789", 0, 0))
    assert.Eq("123456789", string.sub("123456789", -10, 10))
    assert.Eq("123456789", string.sub("123456789", 1, 9))
    assert.Eq("", string.sub("123456789", -10, -20))
    assert.Eq("9", string.sub("123456789", -1))
    assert.Eq("6789", string.sub("123456789", -4))
    assert.Eq("456", string.sub("123456789", -6, -4))
    assert.Eq("234", string.sub("\000123456789", 3, 5))
    assert.Eq("789", ("\000123456789"):sub(8))
  end)

  it("string find", function()
    assert.Eq(3, string.find("123456789", "345"))
    local a, b = string.find("123456789", "345")
    assert.Eq("345", string.sub("123456789", a, b))
    assert.Eq(3, string.find("1234567890123456789", "345", 3))
    assert.Eq(13, string.find("1234567890123456789", "345", 4))
    assert.Nil(string.find("1234567890123456789", "346", 4))
    assert.Eq(13, string.find("1234567890123456789", ".45", -9))
    assert.Nil(string.find("abcdefg", "\0", 5))
    assert.Nil(string.find("", "", 2))
    assert.Nil(string.find("", "aaa", 1))
    assert.Eq(4, ("alo(.)alo"):find("(.)", 1, true))

    local function f(s, p)
      local i, e = string.find(s, p)
      if i then return string.sub(s, i, e) end
    end

    a, b = string.find("", "") -- empty patterns are tricky
    assert.Eq(1, a)
    assert.Eq(0, b)
    a, b = string.find("alo", "")
    assert.Eq(1, a)
    assert.Eq(0, b)
    a, b = string.find("a\0o a\0o a\0o", "a", 1) -- first position
    assert.Eq(1, a)
    assert.Eq(1, b)
    a, b = string.find("a\0o a\0o a\0o", "a\0o", 2) -- starts in the midle
    assert.Eq(5, a)
    assert.Eq(7, b)
    a, b = string.find("a\0o a\0o a\0o", "a\0o", 9) -- starts in the midle
    assert.Eq(9, a)
    assert.Eq(11, b)
    a, b = string.find("a\0a\0a\0a\0\0ab", "\0ab", 2) -- finds at the end
    assert.Eq(9, a)
    assert.Eq(11, b)
    a, b = string.find("a\0a\0a\0a\0\0ab", "b") -- last position
    assert.Eq(11, a)
    assert.Eq(11, b)

    assert.False(string.find("a\0a\0a\0a\0\0ab", "b\0")) -- check ending
    assert.False(string.find("", "\0"))
    assert.Eq(4, string.find("alo123alo", "12"))
    assert.False(string.find("alo123alo", "^12"))
    assert.Eq("alo", f("aloALO", "%l*"))
    assert.Eq("aLo", f("aLo_ALO", "%a*"))
    assert.Eq("aaa", f("aaab", "a*"))
    assert.Eq("aaa", f("aaa", "^.*$"))
    assert.Eq("aa", f("aaa", "ab*a"))
    assert.Eq("aba", f("aba", "ab*a"))
    assert.Eq("aaa", f("aaab", "a+"))
    assert.Eq("aaa", f("aaa", "^.+$"))
    assert.False(f("aaa", "b+"))
    assert.False(f("aaa", "ab+a"))
    assert.Eq("aba", f("aba", "ab+a"))
    assert.Eq("a", f("a$a", ".$"))
    assert.Eq("a$", f("a$a", ".%$"))
    assert.Eq("a$a", f("a$a", ".$."))
    assert.False(f("a$a", "$$"))
    assert.False(f("a$b", "a$"))
    assert.False(f("aaa", "bb*"))
    assert.Eq("aaa", f("aaa", "^.-$"))
    assert.Eq("baaabaaabaaab", f("aabaaabaaabaaaba", "b.*b"))
    assert.Eq("baaab", f("aabaaabaaabaaaba", "b.-b"))
    assert.Eq("xo", f("alo xo", ".o$"))
    assert.Eq("isto", f(" \n isto é assim", "%S%S*"))
    assert.Eq("?", f("um caracter ? extra", "[^%sa-z]"))
    assert.Eq("á", f("á", "á?"))
    assert.Eq("ábl", f("ábl", "á?b?l?"))
    assert.Eq("aa", f("aa", "^aa?a?a"))
    assert.Eq("áb", f("]]]áb", "[^]]+"))
    assert.Eq("0a", f("0alo alo", "%x*"))
    assert.Eq("alo alo", f("alo alo", "%C+"))

    assert.Eq("xuxu", f("  \n\r*&\n\r   xuxu  \n\n", "%g%g%g+"))
    -- these patterns can only ever match the empty string, so find still reports a
    -- (zero-length) match rather than failing outright: f() returns "", not nil.
    assert.Eq("", f("aaa", "b*"))
    assert.Eq("", f("a$a", "$"))
    assert.Eq("", f("", "b*"))
    assert.Eq("", f("aaab", "a-"))
    assert.Eq("", f("", "a?"))
    assert.Eq("ábl", f("  ábl", "á?b?l?"))

    assert.Eq("assim", f(" \n isto é assim", "[a-z]*$"))
    assert.Eq("assim", f(" \n isto é assim", "%S*$"))
  end)

  it("string len", function()
    assert.Eq(0, string.len(""))
    assert.Eq(3, string.len("\0\0\0"))
    assert.Eq(10, string.len("1234567890"))
    assert.Eq(0, #"")
    assert.Eq(3, #"\0\0\0")
    assert.Eq(10, #"1234567890")
  end)

  it("string byte", function()
    assert.Eq(97, string.byte("a"))
    assert.Eq(92, string.byte("\x5c"))
    assert.Eq(255, string.byte("\255"))
    assert.Eq(255, string.byte(string.char(255)))
    assert.Eq(0, string.byte(string.char(0)))
    assert.Eq(0, string.byte("\0"))
    assert.Eq(120, string.byte("\0\0alo\0x", -1))
    assert.Eq(120, string.byte("x"))
    assert.Eq(string.byte("\0\0alo\0x", -1), string.byte("x"))
    assert.Eq(97, string.byte("ba", 2))
    assert.Eq(97, string.byte("ba", 2, -1))
    assert.Eq(97, string.byte("ba", 2, 2))
    assert.Nil(string.byte(""))
    assert.Nil(string.byte("hi", -3))
    assert.Nil(string.byte("hi", 3))
    assert.Nil(string.byte("hi", 9, 10))
    assert.Nil(string.byte("hi", 2, 1))
  end)

  it("string char", function()
    assert.Eq("", string.char())
    assert.Eq("a", string.char(97))
    assert.Eq("\xff", string.char(255))
    assert.Eq("\0\xe4\0", string.char(0, string.byte("\xe4"), 0))
    assert.Eq("\xe4l\0óu", string.char(string.byte("\xe4l\0óu", 1, -1)))
    assert.Eq("", string.char(string.byte("\xe4l\0óu", 1, 0)))
    assert.Eq("\xe4l\0óu", string.char(string.byte("\xe4l\0óu", 1, 100)))
  end)

  it("string upper", function() assert.Eq("AB\0C", string.upper("ab\0c")) end)

  it("string lower", function() assert.Eq("\0abcc%$", string.lower("\0ABCc%$")) end)

  it("string rep", function()
    assert.Eq("", string.rep("teste", 0))
    assert.Eq("tés\00têtés\00tê", string.rep("tés\00tê", 2))
    assert.Eq("", string.rep("", 10))
    assert.Eq("", string.rep("teste", 0, "xuxu"))
    assert.Eq("teste", string.rep("teste", 1, "xuxu"))
    assert.Eq("\1\0\1\0\0\1\0\1", string.rep("\1\0\1", 2, "\0\0"))
    assert.Eq(string.rep("", 10, "."), string.rep(".", 9))
  end)

  it("string reverse", function()
    assert.Eq("", string.reverse(""))
    assert.Eq("43210", string.reverse("01234"))
  end)

  it("to string", function()
    assert.Eq("string", type(tostring(nil)))
    assert.Eq("string", type(tostring(12)))
    assert.Eq("table:", string.sub(tostring({}), 1, 6))
    assert.Eq("function:", string.sub(tostring(print), 1, 9))
    assert.Eq(1, #tostring("\0"))
    assert.Eq("true", tostring(true))
    assert.Eq("false", tostring(false))
    assert.Eq("-1203", tostring(-1203))
    assert.Eq("1203.125", tostring(1203.125))
    assert.Eq("-0.5", tostring(-0.5))
    assert.Eq("-32767", tostring(-32767))
    assert.Eq("0.1", tostring(0.1))
    assert.Eq("12", "" .. 12)
    assert.Eq("12.1", 12.1 .. "")
    assert.Eq("-1203.1", tostring(-1203 + -0.1))
  end)

  it("string format", function()
    local x = '"ílo"\n\\'
    assert.Eq([["\x00"]], string.format("%q", "\0"))
    assert.Eq(x, load(string.format("return %q", x))())

    x = "\0\1\0023\5\0009"
    assert.Eq(x, load(string.format("return %q", x))())
    assert.Eq("\0\xe4\0b8c\0", string.format("\0%c\0%c%x\0", string.byte("\xe4"), string.byte("b"), 140))
    assert.Eq("", string.format(""))
    assert.Eq(
      string.format("%c", 34) .. string.format("%c", 48) .. string.format("%c", 90) .. string.format("%c", 100),
      string.format("%1c%-c%-1c%c", 34, 48, 90, 100)
    )
    assert.Eq("not be\0 is not \0be", string.format("%s\0 is not \0%s", "not be", "be"))
    assert.Eq("%10 0000000023", string.format("%%%d %010d", 10, 23))
    assert.Eq(10.3, tonumber(string.format("%f", 10.3)))
    assert.Eq('"a' .. string.rep(" ", 49) .. '"', string.format('"%-50s"', "a"))
    assert.Eq("-" .. string.rep("%", 20) .. ".20s", string.format("-%.20s.20s", string.rep("%", 2000)))
    assert.Eq(
      string.format("%q", "-" .. string.rep("%", 2000) .. ".20s"),
      string.format('"-%20s.20s"', string.rep("%", 2000))
    )
    assert.Eq("0x1.999999999999ap-4", string.format("%q", 0.1))
    assert.Eq("0x1p+1", string.format("%q", 2.0))
    for _, f in ipairs({ 0.1, 2.0, -0.0, 1 / 3, 1e300, -2.5e-300, math.huge, -math.huge }) do
      local back = load("return " .. string.format("%q", f))()
      assert.Eq("float", math.type(back))
      assert.Eq(f, back)
    end
    assert.Eq("nil", string.format("%q", nil))
    assert.Eq("true", string.format("%q", true))
    assert.Eq("false", string.format("%q", false))
    assert.Eq('"test"', string.format("%q", "test"))
    assert.Eq("\0\0\0\1\0", string.format("\0%s\0", "\0\0\1"))
    assert.Eq("nil true", string.format("%s %s", nil, true))
    assert.Eq("false true", string.format("%s %.4s", false, true))
    assert.Eq("fal tru", string.format("%.3s %.3s", false, true))
    assert.Eq("0", string.format("%x", 0.0))
    assert.Eq("00", string.format("%02x", 0.0))
    assert.Eq("FFFFFFFF", string.format("%08X", 0xFFFFFFFF))
    assert.Eq("+0031501", string.format("%+08d", 31501))
    assert.Eq("-0030927", string.format("%+08d", -30927))
    assert.Eq("7fffffff", string.format("%x", 0x7fffffff))
    assert.Eq("80000000", string.sub(string.format("%x", -0x80000000), -8))
    assert.Eq("2147483647", string.format("%d", 0x7fffffff))
    assert.Eq("-2147483648", string.format("%d", -0x80000000))
    assert.Eq("4294967295", string.format("%u", 0xffffffff))
    assert.Eq("125715", string.format("%o", 0xABCD))
    assert.Eq("         012", string.format("%#12o", 10))
    assert.Eq("      0x64", string.format("%#10x", 100))
    assert.Eq("0X64             ", string.format("%#-17X", 100))
    assert.Eq("-000000000100", string.format("%013i", -100))
    assert.Eq("-00100", string.format("%2.5d", -100))
    assert.Eq("0", string.format("%.u", 0))
    assert.Eq("+000000000100.", string.format("%+#014.0f", 100))
    assert.Eq("a               ", string.format("%-16c", 97))
    assert.Eq("+1.5", string.format("%+.3G", 1.5))
    assert.Eq("", string.format("%.0s", "alo"))
    assert.Eq("", string.format("%.s", "alo"))
  end)

  it("gmatch coroutines", function()
    -- bug in Lua 5.3.2
    -- 'gmatch' iterator does not work across coroutines
    local f = string.gmatch("1 2 3 4 5", "%d+")
    assert.Eq("1", f())
    local co = coroutine.wrap(f)
    assert.Eq("2", co())
  end)

  it("string match", function()
    assert.Eq("xyz", string.match("alo xyzK", "(%w+)K"))
    assert.Eq("", string.match("254 K", "(%d*)K"))
    assert.Eq("", string.match("alo ", "(%w*)$"))
    assert.False(string.match("alo ", "(%w+)$"))

    -- "\xe2" (not "â"): patterns match bytes, not UTF-8 runes, so each "." here must
    -- line up with a single byte for the nested capture structure below to hold.
    local a, b, c, d, e = string.match("\xe2lo alo", "^(((.).). (%w*))$")
    assert.Eq("\xe2lo alo", a)
    assert.Eq("\xe2l", b)
    assert.Eq("\xe2", c)
    assert.Eq("alo", d)
    assert.Nil(e)

    a, b, c, d = string.match("0123456789", "(.+(.?)())")
    assert.Eq("0123456789", a)
    assert.Eq("", b)
    assert.Eq(11, c)
    assert.Eq(nil, d)

    assert.Eq("alo ", string.match(" alo aalo allo", "%f[%S](.-%f[%s].-%f[%S])"))
    assert.Eq("\0\1\2", string.match("ab\0\1\2c", "[\0-\2]+"))
    assert.Eq("\0", string.match("ab\0\1\2c", "[\0-\0]+"))
    assert.Eq("\0efg\0\1e\1", string.match("abc\0efg\0\1e\1g", "%b\0\1"))
    assert.Eq("\0\0\0", string.match("abc\0\0\0", "%\0+"))
    assert.Eq("\0\0", string.match("abc\0\0\0", "%\0%\0?"))
    assert.Eq("aaab", string.match("aaab", ".*b"))
    assert.Eq("aaa", string.match("aaa", ".*a"))
    assert.Eq("b", string.match("b", ".*b"))
    assert.Eq("aaab", string.match("aaab", ".+b"))
    assert.Eq("aaa", string.match("aaa", ".+a"))
    assert.False(string.match("b", ".+b"))
    assert.Eq("ab", string.match("aaab", ".?b"))
    assert.Eq("aa", string.match("aaa", ".?a"))
    assert.Eq("b", string.match("b", ".?b"))
  end)

  it("string gmatch", function()
    local function range(i, j)
      if i < j then return i, range(i + 1, j) end
      return i
    end

    local abc = string.char(range(0, 127)) .. string.char(range(128, 255))
    assert.Len(abc, 256)

    local function strset(p)
      local res = { s = "" }
      string.gsub(abc, p, function(c) res.s = res.s .. c end)
      return res.s
    end

    assert.Len(strset("[\200-\210]"), 11)
    assert.Eq(strset("[a-z]"), "abcdefghijklmnopqrstuvwxyz")
    assert.Eq(strset("[a-z%d]"), strset("[%da-uu-z]"))
    assert.Eq(strset("[a-]"), "-a")
    assert.Eq(strset("[^%W]"), strset("[%w]"))
    assert.Eq(strset("[]%%]"), "%]")
    assert.Eq(strset("[a%-z]"), "-az")
    assert.Eq(strset("[%^%[%-a%]%-b]"), "-[]^ab")
    assert.Eq(strset("%Z"), strset("[\1-\255]"))
    assert.Eq(strset("."), strset("[\1-\255%z]"))
    assert.Eq(string.find("(álo)", "%(á"), 1)
    assert.Eq(string.gsub("ülo ülo", "ü", "x"), "xlo xlo")
    assert.Eq(string.gsub("alo úlo  ", " +$", ""), "alo úlo") -- trim
    assert.Eq(string.gsub("  alo alo  ", "^%s*(.-)%s*$", "%1"), "alo alo") -- double trim
    assert.Eq(string.gsub("alo  alo  \n 123\n ", "%s+", " "), "alo alo 123 ")
    assert.Eq(string.gsub("alo alo", "()[al]", "%1"), "12o 56o")
    assert.Eq(string.gsub("abc=xyz", "(%w*)(%p)(%w+)", "%3%2%1-%0"), "xyz=abc-abc=xyz")
    assert.Eq(string.gsub("abc", "%w", "%1%0"), "aabbcc")
    assert.Eq(string.gsub("abc", "%w+", "%0%1"), "abcabc")
    assert.Eq(string.gsub("áéí", "$", "\0óú"), "áéí\0óú")
    assert.Eq(string.gsub("", "^", "r"), "r")
    assert.Eq(string.gsub("", "$", "r"), "r")

    do -- new (5.3.3) semantics for empty matches
      assert.Eq(string.gsub("a b cd", " *", "-"), "-a-b-c-d-")

      local res = ""
      local sub = "a  \nbc\t\td"
      local i = 1
      for p, e in string.gmatch(sub, "()%s*()") do
        res = res .. string.sub(sub, i, p - 1) .. "-"
        i = e
      end
      assert.Eq(res, "-a-b-c-d-")
    end

    assert.Eq(string.gsub("um (dois) tres (quatro)", "(%(%w+%))", string.upper), "um (DOIS) tres (QUATRO)")

    do
      local function setglobal(n, v) rawset(_G, n, v) end
      string.gsub("a=roberto,roberto=a", "(%w+)=(%w%w*)", setglobal)
      assert.Eq(_G.a, "roberto")
      assert.Eq(_G.roberto, "a")
      _G.a = nil
      _G.roberto = nil
    end

    function f(a, b) return string.gsub(a, ".", b) end

    assert.Eq(
      string.gsub("trocar tudo em |teste|b| é |beleza|al|", "|([^|]*)|([^|]*)|", f),
      "trocar tudo em bbbbb é alalalalalal"
    )

    local function dostring(s) return load(s, "")() or "" end
    assert.Eq(string.gsub("alo $a='x'$ novamente $return a$", "$([^$]*)%$", dostring), "alo  novamente x")

    local x = string.gsub("$x=string.gsub('alo', '.', string.upper)$ assim vai para $return x$", "$([^$]*)%$", dostring)
    assert.Eq(x, " assim vai para ALO")
    _G.a, _G.x = nil

    local positions = {}
    local s = "a alo jose  joao"
    local r = string.gsub(s, "()(%w+)()", function(a, w, b)
      assert.Eq(string.len(w), b - a)
      positions[a] = b - a
    end)
    assert(s == r and positions[1] == 1 and positions[3] == 3 and positions[7] == 4 and positions[13] == 4)

    local function isbalanced(s) return not string.find(string.gsub(s, "%b()", ""), "[()]") end

    assert.True(isbalanced("(9 ((8))(\0) 7) \0\0 a b ()(c)() a"))
    assert.False(isbalanced("(9 ((8) 7) a b (\0 c) a"))
    assert.Eq(string.gsub("alo 'oi' alo", "%b''", '"'), 'alo " alo')

    local tbl = { "apple", "orange", "lime", n = 0 }
    assert.Eq(
      string.gsub("x and x and x", "x", function()
        tbl.n = tbl.n + 1
        return tbl[tbl.n]
      end),
      "apple and orange and lime"
    )

    tbl = { n = 0 }
    string.gsub("first second word", "%w%w*", function(w)
      tbl.n = tbl.n + 1
      tbl[tbl.n] = w
    end)
    assert.Eq(tbl[1], "first")
    assert.Eq(tbl[2], "second")
    assert.Eq(tbl[3], "word")
    assert.Eq(tbl.n, 3)

    tbl = { n = 0 }
    assert.Eq(
      string.gsub("first second word", "%w+", function(w)
        tbl.n = tbl.n + 1
        tbl[tbl.n] = w
      end, 2),
      "first second word"
    )
    assert.Eq(tbl[1], "first")
    assert.Eq(tbl[2], "second")
    assert.Nil(tbl[3])

    assert.Error(function() string.gsub("alo", ".", { a = {} }) end, "invalid replacement value")
    assert.Error(function() string.gsub("alo", "(%0)", "a") end, "invalid capture index")
    assert.Error(function() string.gsub("alo", "(%1)", "a") end, "invalid capture index")
    assert.Error(function() string.gsub("alo", ".", "%x") end, "invalid use of")

    local a = string.rep("a", 300000)
    assert.True(string.find(a, "^a*.?$"))
    assert.False(string.find(a, "^a*.?b$"))
    assert.True(string.find(a, "^a-.?$"))

    -- bug in 5.1.2
    a = string.rep("a", 10000) .. string.rep("b", 10000)
    assert.False(pcall(string.gsub, a, "b"))

    -- recursive nest of gsubs
    local function rev(s)
      return string.gsub(s, "(.)(.+)", function(c, s1) return rev(s1) .. c end)
    end

    local x = "abcdef"
    assert.Eq(rev(rev(x)), x)

    -- gsub with tables
    assert.Eq(string.gsub("alo alo", ".", {}), "alo alo")
    assert.Eq(string.gsub("alo alo", "(.)", { a = "AA", l = "" }), "AAo AAo")
    assert.Eq(string.gsub("alo alo", "(.).", { a = "AA", l = "K" }), "AAo AAo")
    assert.Eq(string.gsub("alo alo", "((.)(.?))", { al = "AA", o = false }), "AAo AAo")
    assert.Eq(string.gsub("alo alo", "().", { "x", "yy", "zzz" }), "xyyzzz alo")

    local replTbl = {}
    setmetatable(replTbl, {
      __index = function(_, s) return string.upper(s) end,
    })
    assert.Eq(string.gsub("a alo b hi", "%w%w+", replTbl), "a ALO b HI")

    -- tests for gmatch
    local a = 0
    for i in string.gmatch("abcde", "()") do
      assert.Eq(i, a + 1)
      a = i
    end
    assert.Eq(a, 6)

    tbl = { n = 0 }
    for w in string.gmatch("first second word", "%w+") do
      tbl.n = tbl.n + 1
      tbl[tbl.n] = w
    end
    assert.Eq(tbl[1], "first")
    assert.Eq(tbl[2], "second")
    assert.Eq(tbl[3], "word")

    tbl = { 3, 6, 9 }
    for i in string.gmatch("xuxx uu ppar r", "()(.)%2") do
      assert.Eq(i, table.remove(tbl, 1))
    end
    assert.Eq(#tbl, 0)

    tbl = {}
    for i, j in string.gmatch("13 14 10 = 11, 15= 16, 22=23", "(%d+)%s*=%s*(%d+)") do
      tbl[tonumber(i)] = tonumber(j)
    end
    a = 0
    for k, v in pairs(tbl) do
      assert.Eq(k + 1, v + 0)
      a = a + 1
    end
    assert.Eq(a, 3)

    do -- init parameter in gmatch
      local s = 0
      for k in string.gmatch("10 20 30", "%d+", 3) do
        s = s + tonumber(k)
      end
      assert.Eq(s, 50)

      s = 0
      for k in string.gmatch("11 21 31", "%d+", -4) do
        s = s + tonumber(k)
      end
      assert.Eq(s, 32)

      -- there is an empty string at the end of the subject
      s = 0
      for k in string.gmatch("11 21 31", "%w*", 9) do
        s = s + 1
      end
      assert.Eq(s, 1)

      -- there are no empty strings after the end of the subject
      s = 0
      for k in string.gmatch("11 21 31", "%w*", 10) do
        s = s + 1
      end
      assert.Eq(s, 0)
    end

    -- tests for `%f' (`frontiers')
    assert.Eq(string.gsub("aaa aa a aaa a", "%f[%w]a", "x"), "xaa xa x xaa x")
    assert.Eq(string.gsub("[[]] [][] [[[[", "%f[[].", "x"), "x[]] x]x] x[[[")
    assert.Eq(string.gsub("01abc45de3", "%f[%d]", "."), ".01abc.45de.3")
    assert.Eq(string.gsub("01abc45 de3x", "%f[%D]%w", "."), "01.bc45 de3.")
    assert.Eq(string.gsub("function", "%f[\1-\255]%w", "."), ".unction")
    assert.Eq(string.gsub("function", "%f[^\1-\255]", "."), "function.")

    assert.Eq(string.find("a", "%f[a]"), 1)
    assert.Eq(string.find("a", "%f[^%z]"), 1)
    assert.Eq(string.find("a", "%f[^%l]"), 2)
    assert.Eq(string.find("aba", "%f[a%z]"), 3)
    assert.Eq(string.find("aba", "%f[%z]"), 4)
    assert.False(string.find("aba", "%f[%l%z]"))
    assert.False(string.find("aba", "%f[^%l%z]"))

    local i, e = string.find(" alo aalo allo", "%f[%S].-%f[%s].-%f[%S]")
    assert.Eq(i, 2)
    assert.Eq(e, 5)

    local a = { 1, 5, 9, 14, 17 }
    for k in string.gmatch("alo alo th02 is 1hat", "()%f[%w%d]") do
      assert.Eq(table.remove(a, 1), k)
    end
    assert.Eq(#a, 0)

    -- malformed patterns
    local function malform(p, m)
      m = m or "malformed"
      local r, msg = pcall(string.find, "a", p)
      assert.True(not r and string.find(msg, m))
    end

    malform("(.", "unfinished capture")
    malform(".)", "invalid pattern capture")
    malform("[a")
    malform("[]")
    malform("[^]")
    malform("[a%]")
    malform("[a%")
    malform("%b")
    malform("%ba")
    malform("%")
    malform("%f", "missing")

    -- \0 in patterns
    assert.Eq(string.find("b$a", "$\0?"), 2)
    assert.Eq(string.find("abc\0efg", "%\0"), 4)

    -- magic char after \0
    assert.Eq(string.find("abc\0\0", "\0."), 4)
    assert.Eq(string.find("abcx\0\0abc\0abc", "x\0\0abc\0a."), 4)

    do -- test reuse of original string in gsub
      local s = string.rep("a", 100)
      local r = string.gsub(s, "b", "c") -- no match
      assert.Eq(string.format("%p", s), string.format("%p", r))

      r = string.gsub(s, ".", { x = "y" }) -- no substitutions
      assert.Eq(string.format("%p", s), string.format("%p", r))

      local count = 0
      r = string.gsub(s, ".", function(x)
        assert.Eq(x, "a")
        count = count + 1
        return nil -- no substitution
      end)
      r = string.gsub(r, ".", { b = "x" }) -- "a" is not a key; no subst.
      assert.Eq(count, 100)
      assert.Eq(string.format("%p", s), string.format("%p", r))

      count = 0
      r = string.gsub(s, ".", function(x)
        assert.Eq(x, "a")
        count = count + 1
        return x -- substitution...
      end)
      assert.Eq(count, 100)
      -- no reuse in this case
      assert.Eq(r, s)
      assert.NotEq(string.format("%p", s), string.format("%p", r))
    end
  end)

  it("pack size", function()
    assert.Eq(2, string.packsize("h"))
    assert.Eq(4, string.packsize("l"))
    assert.Eq(4, string.packsize("f"))
    assert.Eq(8, string.packsize("i"))
    assert.Eq(8, string.packsize("d"))
    assert.Eq(8, string.packsize("n"))
    assert.Eq(8, string.packsize("j"))
  end)

  it("pack unpack", function()
    assert.Eq(0xff, string.unpack("B", string.pack("B", 0xff)))
    assert.Eq(0x7f, string.unpack("b", string.pack("b", 0x7f)))
    assert.Eq(-0x80, string.unpack("b", string.pack("b", -0x80)))
    assert.Eq(0xffff, string.unpack("H", string.pack("H", 0xffff)))
    assert.Eq(0x7fff, string.unpack("h", string.pack("h", 0x7fff)))
    assert.Eq(-0x8000, string.unpack("h", string.pack("h", -0x8000)))
    assert.Eq(0xffffffff, string.unpack("L", string.pack("L", 0xffffffff)))
    assert.Eq(0x7fffffff, string.unpack("l", string.pack("l", 0x7fffffff)))
    assert.Eq(-0x80000000, string.unpack("l", string.pack("l", -0x80000000)))
  end)

  it("pack", function()
    local NB = 16
    for i = 1, NB do
      -- small numbers with signal extension ("\xFF...")
      local s = string.rep("\xff", i)
      assert.Eq(string.pack("i" .. i, -1), s)
      assert.Eq(string.packsize("i" .. i), #s)
      assert.Eq(string.unpack("i" .. i, s), -1)
      -- small unsigned number ("\0...\xAA")
      s = "\xAA" .. string.rep("\0", i - 1)
      assert.Eq(string.pack("<I" .. i, 0xAA), s)
      assert.Eq(string.unpack("<I" .. i, s), 0xAA)
      assert.Eq(string.pack(">I" .. i, 0xAA), s:reverse())
      assert.Eq(string.unpack(">I" .. i, s:reverse()), 0xAA)
    end

    local sizeLI = string.packsize("j")
    -- do
    -- local lnum = 0x13121110090807060504030201
    -- local s = string.pack("<j", lnum)
    -- assert.Eq(string.unpack("<j", s), lnum)
    -- assert.Eq(string.unpack("<i" .. sizeLI + 1, s .. "\0"), lnum)
    -- assert.Eq(string.unpack("<i" .. sizeLI + 1, s .. "\0"), lnum)

    -- for i = sizeLI + 1, NB do
    -- s = string.pack("<j", -lnum)
    -- assert.Eq(string.unpack("<j", s), -lnum)
    -- -- strings with (correct) extra bytes
    -- assert.Eq(string.unpack("<i" .. i, s .. ("\xFF"):rep(i - sizeLI)), -lnum)
    -- assert.Eq(string.unpack(">i" .. i, ("\xFF"):rep(i - sizeLI) .. s:reverse()), -lnum)
    -- assert.Eq(string.unpack("<I" .. i, s .. ("\0"):rep(i - sizeLI)), -lnum)
    -- -- overflows
    -- assert.Error(function() return string.unpack("<I" .. i, ("\x00"):rep(i - 1) .. "\1") end, "does not fit")
    -- assert.Error(function() return string.unpack, ">i" .. i, "\1" .. ("\x00"):rep(i - 1) end, "does not fit")
    -- end
    -- end

    -- for i = 1, sizeLI do
    -- local lstr = "\1\2\3\4\5\6\7\8\9\10\11\12\13"
    -- local lnum = 0x13121110090807060504030201
    -- local n = lnum & ~(-1 << (i * 8))
    -- local s = string.sub(lstr, 1, i)
    -- assert.Eq(string.pack("<i" .. i, n), s)
    -- assert.Eq(string.pack(">i" .. i, n), s:reverse())
    -- assert.Eq(string.unpack(">i" .. i, s:reverse()), n)
    -- end

    -- sign extension
    do
      local u = 0xf0
      for i = 1, sizeLI - 1 do
        assert.Eq(string.unpack("<i" .. i, "\xf0" .. ("\xff"):rep(i - 1)), -16)
        assert.Eq(string.unpack(">I" .. i, "\xf0" .. ("\xff"):rep(i - 1)), u)
        u = u * 256 + 0xff
      end
    end

    -- mixed endianness
    do
      assert.Eq(string.pack(">i2 <i2", 10, 20), "\0\10\20\0")
      local a, b = string.unpack("<i2 >i2", "\10\0\0\20")
      assert.Eq(a, 10)
      assert.Eq(b, 20)
      assert.Eq(string.pack("=i4", 2001), string.pack("i4", 2001))
    end

    assert.Error(function() return string.pack("i0", 0) end, "out of limits")
    assert.Error(function() return string.pack("i" .. NB + 1, 0) end, "out of limits")
    assert.Error(function() return string.pack("!" .. NB + 1, 0) end, "out of limits")
    assert.Error(function() return string.pack("Xi" .. NB + 1, 0) end, "%(17%) out of limits %[1,16%]")
    assert.Error(function() return string.pack("i3r", 0) end, "invalid format option 'r'")
    assert.Error(function() return string.pack("!4i3", 0) end, "not power of 2")
    assert.Error(function() return string.pack("c", "") end, "missing size")
    assert.Error(function() return string.unpack("i16", string.rep("\3", 16)) end, "16%-byte integer")
    assert.Error(function() return string.packsize("s") end, "variable%-length format")
    assert.Error(function() return string.packsize("z") end, "variable%-length format")

    -- overflow in option size  (error will be in digit after limit)
    assert.Error(function() return string.packsize("c1" .. string.rep("0", 40)) end, "invalid format")
    if string.pack("i2", 1) == "\1\0" then
      assert.Eq(string.pack("f", 24), string.pack("<f", 24))
    else
      assert.Eq(string.pack("f", 24), string.pack(">f", 24))
    end

    for _, n in ipairs({ 0, -1.1, 1.9, 1 / 0, -1 / 0, 1e20, -1e20, 0.1, 2000.7 }) do
      assert.Eq(string.unpack("n", string.pack("n", n)), n)
      assert.Eq(string.unpack("<n", string.pack("<n", n)), n)
      assert.Eq(string.unpack(">n", string.pack(">n", n)), n)
      assert.Eq(string.pack("<f", n), string.pack(">f", n):reverse())
      assert.Eq(string.pack(">d", n), string.pack("<d", n):reverse())
    end

    -- for non-native precisions, test only with "round" numbers
    for _, n in ipairs({ 0, -1.5, 1 / 0, -1 / 0, 1e10, -1e9, 0.5, 2000.25 }) do
      assert.Eq(string.unpack("<f", string.pack("<f", n)), n)
      assert.Eq(string.unpack(">f", string.pack(">f", n)), n)
      assert.Eq(string.unpack("<d", string.pack("<d", n)), n)
      assert.Eq(string.unpack(">d", string.pack(">d", n)), n)
    end

    do
      local s = string.rep("abc", 1000)
      assert.Eq(string.pack("zB", s, 247), s .. "\0\xF7")
      local s1, b = string.unpack("zB", s .. "\0\xF9")
      assert.Eq(b, 249)
      assert.Eq(s1, s)
      assert.Eq(string.unpack("s", string.pack("s", s)), s)
      assert.Error(function() return string.pack("s1", s) end, "does not fit")
      assert.Error(function() return string.pack("z", "alo\0") end, "contains zeros")
      assert.Error(function() return string.unpack("zc10000000", "alo") end, "unfinished string")
      for i = 2, NB do
        s1 = string.pack("s" .. i, s)
        assert.Eq(string.unpack("s" .. i, s1), s)
        assert.Eq(#s1, #s + i)
      end
    end

    do
      local x = string.pack("s", "alo")
      assert.Error(function() return string.unpack("s", x:sub(1, -2)) end, "too short")
      assert.Error(function() return string.unpack("c5", "abcd") end, "too short")
      assert.Error(function() return string.pack("s100", "alo") end, "out of limits")
    end

    do
      assert.Eq("", string.pack("c0", ""))
      assert.Eq(0, string.packsize("c0"))
      assert.Eq("", string.unpack("c0", ""))
      assert.Eq("abc", string.pack("<! c3", "abc"))
      assert.Eq(3, string.packsize("<! c3"))
      assert.Eq("abcdef", string.pack(">!4 c6", "abcdef"))
      assert.Eq("123", string.pack("c3", "123"))
      assert.Eq("", string.pack("c0", ""))
      assert.Eq("123456\0\0", string.pack("c8", "123456"))
      assert.Eq(string.rep("\0", 88) .. "X", string.pack("c88 c1", "", "X"))
      assert.Eq("ab" .. string.rep("\0", 188 - 2) .. "X\1", string.pack("c188 c2", "ab", "X\1"))
      local a, b, c = string.unpack("!4 z c3", "abcdefghi\0xyz")
      assert.Eq("abcdefghi", a)
      assert.Eq("xyz", b)
      assert.Eq(14, c)
      assert.Error(function() return string.pack("c3", "1234") end, "longer than")
    end

    -- testing multiple types and sequence
    do
      local x = string.pack("<b h b f d f n i", 1, 2, 3, 4, 5, 6, 7, 8)
      assert.Eq(#x, string.packsize("<b h b f d f n i"))
      local a, b, c, d, e, f, g, h = string.unpack("<b h b f d f n i", x)
      assert.Eq(a, 1)
      assert.Eq(b, 2)
      assert.Eq(c, 3)
      assert.Eq(d, 4)
      assert.Eq(e, 5)
      assert.Eq(f, 6)
      assert.Eq(g, 7)
      assert.Eq(h, 8)
    end

    do
      local a, b, c, d, e, f, g, x, pos

      assert.Eq(string.pack(" < i1 i2 ", 2, 3), "\2\3\0") -- no alignment by default
      x = string.pack(">!8 b Xh i4 i8 c1 Xi8", -12, 100, 200, "\xEC")
      assert.Eq(#x, string.packsize(">!8 b Xh i4 i8 c1 Xi8"))
      assert.Eq(x, "\xf4" .. "\0\0\0" .. "\0\0\0\100" .. "\0\0\0\0\0\0\0\xC8" .. "\xEC" .. "\0\0\0\0\0\0\0")
      a, b, c, d, pos = string.unpack(">!8 c1 Xh i4 i8 b Xi8 XI XH", x)
      assert.Eq(a, "\xF4")
      assert.Eq(b, 100)
      assert.Eq(c, 200)
      assert.Eq(d, -20)
      assert.Len(x, (pos - 1))

      x = string.pack(">!4 c3 c4 c2 z i4 c5 c2 Xi4", "abc", "abcd", "xz", "hello", 5, "world", "xy")
      assert.Eq(x, "abcabcdxzhello\0\0\0\0\0\5worldxy\0")
      a, b, c, d, e, f, g, pos = string.unpack(">!4 c3 c4 c2 z i4 c5 c2 Xh Xi4", x)
      assert.Eq(a, "abc")
      assert.Eq(b, "abcd")
      assert.Eq(c, "xz")
      assert.Eq(d, "hello")
      assert.Eq(e, 5)
      assert.Eq(f, "world")
      assert.Eq(g, "xy")
      assert.Eq((pos - 1) % 4, 0)

      x = string.pack(" b b Xd b Xb x", 1, 2, 3)
      assert.Eq(string.packsize(" b b Xd b Xb x"), 4)
      assert.Eq(x, "\1\2\3\0")
      a, b, c, pos = string.unpack("bbXdb", x)
      assert.Eq(a, 1)
      assert.Eq(b, 2)
      assert.Eq(c, 3)
      assert.Eq(pos, #x)

      -- only alignment
      assert.Eq(string.packsize("!8 xXi8"), 8)
      assert.Eq(string.unpack("!8 xXi8", "0123456701234567"), 9)
      assert.Eq(string.packsize("!8 xXi2"), 2)
      assert.Eq(string.unpack("!8 xXi2", "0123456701234567"), 3)
      assert.Eq(string.packsize("!2 xXi2"), 2)
      assert.Eq(string.unpack("!2 xXi2", "0123456701234567"), 3)
      assert.Eq(string.packsize("!2 xXi8"), 2)
      assert.Eq(string.unpack("!2 xXi8", "0123456701234567"), 3)
      assert.Eq(string.packsize("!16 xXi16"), 16)
      assert.Eq(string.unpack("!16 xXi16", "0123456701234567"), 17)

      assert.Error(function() return string.pack("X") end, "invalid next option")
      assert.Error(function() return string.pack("XXi", "") end, "invalid next option")
      assert.Error(function() return string.pack("X i", "") end, "invalid next option")
      assert.Error(function() return string.pack("Xci", "") end, "invalid next option")
    end

    do -- testing initial position
      local x = string.pack("i4i4i4i4", 1, 2, 3, 4)
      for pos = 1, 16, 4 do
        local i, p = string.unpack("i4", x, pos)
        assert.Eq(i, pos // 4 + 1)
        assert.Eq(p, pos + 4)
      end

      -- with alignment
      for pos = 0, 12 do -- will always round position to power of 2
        local i, p = string.unpack("!4 i4", x, pos + 1)
        assert.Eq(i, (pos + 3) // 4 + 1)
        assert.Eq(p, i * 4 + 1)
      end

      -- negative indices
      local i, p = string.unpack("!4 i4", x, -4)
      assert.Eq(i, 4)
      assert.Eq(p, 17)
      i, p = string.unpack("!4 i4", x, -7)
      assert.Eq(i, 4)
      assert.Eq(p, 17)
      i, p = string.unpack("!4 i4", x, -#x)
      assert.Eq(i, 1)
      assert.Eq(p, 5)

      -- limits
      for i = 1, #x + 1 do
        assert.Eq(string.unpack("c0", x, i), "")
      end
      assert.Error(function() return string.unpack("c0", x, #x + 2) end, "out of string")
    end
  end)

  it("float to string", function()
    assert.Eq("2.0", tostring(2.0))
    assert.Eq("-0.0", tostring(-0.0))
    assert.Eq("0.1", tostring(0.1))
    assert.Eq("0.33333333333333", tostring(1 / 3))
    assert.Eq("1e+15", tostring(1e15))
    assert.Eq("1e+14", tostring(1e14))
    assert.Eq("10000000000000.0", tostring(1e13))
    assert.Eq("9.007199254741e+15", tostring(2 ^ 53))
    assert.Eq("-1.5e-07", tostring(-1.5e-7))
    assert.Eq("inf", tostring(math.huge))
    assert.Eq("-inf", tostring(-math.huge))
    assert.Eq("2", tostring(2))
    local x = 2.0
    assert.Eq("2.0", x .. "")
    assert.Eq("2.0", 2.0 .. "")
    assert.Eq("1.0,2,0.5", table.concat({ 1.0, 2, 0.5 }, ","))
    assert.Eq("2.0|  1.0|", string.format("%s|%5s|", 2.0, 1.0))
    assert.Eq("2", string.format("%g", 2.0))
  end)

  it("hex float format", function()
    assert.Eq("0x1p+0", string.format("%a", 1.0))
    assert.Eq("0X1P-1", string.format("%A", 0.5))
    assert.Eq("0x1.000p+0", string.format("%.3a", 1.0))
    assert.Eq("      0x1p+0", string.format("%12a", 1.0))
    assert.Eq("0x1p+0      ", string.format("%-12a", 1.0))
    assert.Eq("0x1p+10", string.format("%a", 1024.0))
  end)

  it("numbers as string arguments", function()
    assert.Eq(3, string.len(2.5))
    assert.Eq(2, string.len(10))
    assert.Eq("1E+15", string.upper(1e15))
    assert.Eq("1212", string.rep(12, 2))
    assert.Eq("23", string.sub(12345, 2, 3))
    assert.Eq(55, string.byte(7))
    assert.Eq(3, string.find(123456, 34))
    assert.Eq("1x34", (string.gsub(1234, 2, "x")))
    assert.Eq("a9", (string.gsub("a1", "%d", 9)))
    assert.Eq("2.0", string.format(2.0))
    assert.Eq("x0x0x", string.rep("x", 3, 0))
    assert.Eq("102", table.concat({ 1, 2 }, 0))
    local x = 2.5
    assert.Eq(3, string.len(x))
    assert.Eq("float", math.type(x))
    assert.Error(function() string.len({}) end, "bad argument #1 to 'len' %(string expected, got table%)")
  end)

  it("numeric strings as number arguments", function()
    assert.Eq("xxx", string.rep("x", "3"))
    assert.Eq("AB", string.char("65", " 66 "))
    assert.Eq("el", string.sub("hello", "2", "3.0"))
    assert.Eq(97, ("ab"):byte("1"))
    assert.Eq("10|  2.2|ff|A", string.format("%d|%5.1f|%x|%c", "10", "2.25", "255", "65"))
    assert.Eq(255, tonumber("ff", "16"))
    assert.Eq(255, tonumber("ff", 16.0))
    assert.Error(function() tonumber("ff", 16.5) end, "number has no integer representation")
    assert.Error(function() string.rep("x", "abc") end, "number expected, got string")
    local tb = { 1, 2, 3 }
    table.insert(tb, "2", "x")
    assert.Eq({ 1, "x", 2, 3 }, tb)
  end)
end)
