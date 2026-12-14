describe("literals", function()
  it("basic", function()
    local fn, err = load("x \v\f = \t 'a\0a' \v\f\f")
    assert.NotNil(fn, err)
    fn()
    assert.Eq("a\0a", x)
    assert.Len(x, 3)

    assert.Eq(
      "\n\"'\\",
      [[

"'\]]
    )

    assert.NotNil(string.find("\a\b\f\n\r\t\v", "^%c%c%c%c%c%c%c$"))
    assert.Eq("\09912", "c12")
    assert.Eq("\99ab", "cab")
    assert.Eq("\099", "\99")
    assert.Eq("\099\n", "c\10")
    assert.Eq("\0\0\0alo", "\0" .. "\0\0" .. "alo")
    assert.Eq(010 .. 020 .. -030, "1020-30")
    assert.Eq("\x00\x05\x10\x1f\x3C\xfF\xe8", "\0\5\16\31\60\255\232")
    assert.Eq("\u{0}\u{00000000}\x00\0", string.char(0, 0, 0, 0))
    assert.Eq("\u{0}\u{7F}", "\x00\x7F")
    assert.Eq("\u{80}\u{7FF}", "\xC2\x80\xDF\xBF")
    assert.Eq("\u{800}\u{FFFF}", "\xE0\xA0\x80\xEF\xBF\xBF")
    assert.Eq("\u{10000}\u{1FFFFF}", "\xF0\x90\x80\x80\xF7\xBF\xBF\xBF")
    assert.Eq("\u{200000}\u{3FFFFFF}", "\xF8\x88\x80\x80\x80\xFB\xBF\xBF\xBF\xBF")
    assert.Eq("\u{4000000}\u{7FFFFFFF}", "\xFC\x84\x80\x80\x80\x80\xFD\xBF\xBF\xBF\xBF\xBF")

    assert.Eq(
      "abc\z
        def\z
        ghi\z
       ",
      "abcdefghi"
    )
  end)

  it("lex errors", function()
    local function lexerror(s, err)
      local st, msg = load("return " .. s, "")
      if err ~= "<eof>" then err = err .. "'" end
      assert.False(st)
      assert.True(string.find(msg, "near .-" .. err))
    end

    lexerror([["abc\x"]], [[\x"]])
    lexerror([["abc\x]], [[\x]])
    lexerror([["\x]], [[\x]])
    lexerror([["\x5"]], [[\x5"]])
    lexerror([["\x5]], [[\x5]])
    lexerror([["\xr"]], [[\xr]])
    lexerror([["\xr]], [[\xr]])
    lexerror([["\x.]], [[\x.]])
    lexerror([["\x8%"]], [[\x8%%]])
    lexerror([["\xAG]], [[\xAG]])
    lexerror([["\g"]], [[\g]])
    lexerror([["\g]], [[\g]])
    lexerror([["\."]], [[\%.]])

    lexerror([["\999"]], [[\999"]])
    lexerror([["xyz\300"]], [[\300"]])
    lexerror([["   \256"]], [[\256"]])

    -- errors in UTF-8 sequences
    lexerror([["abc\u{100000000}"]], [[abc\u{100000000]]) -- too large
    lexerror([["abc\u11r"]], [[abc\u1]]) -- missing '{'
    lexerror([["abc\u"]], [[abc\u"]]) -- missing '{'
    lexerror([["abc\u{11r"]], [[abc\u{11r]]) -- missing '}'
    lexerror([["abc\u{11"]], [[abc\u{11"]]) -- missing '}'
    lexerror([["abc\u{11]], [[abc\u{11]]) -- missing '}'
    lexerror([["abc\u{r"]], [[abc\u{r]]) -- no digits

    -- unfinished strings
    lexerror("[=[alo]]", "<eof>")
    lexerror("[=[alo]=", "<eof>")
    lexerror("[=[alo]", "<eof>")
    lexerror("'alo", "<eof>")
    lexerror("'alo \\z  \n\n", "<eof>")
    lexerror("'alo \\z", "<eof>")
    lexerror([['alo \98]], "<eof>")
  end)

  it("variable names", function()
    -- valid characters in variable names
    for i = 0, 255 do
      local s = string.char(i)
      assert(not string.find(s, "[a-zA-Z_]") == not load(s .. "=1", ""))
      assert(not string.find(s, "[a-zA-Z_0-9]") == not load("a" .. s .. "1 = 1", ""))
    end

    -- long variable names
    local var1 = string.rep("a", 15000) .. "1"
    local var2 = string.rep("a", 15000) .. "2"
    local prog = string.format(
      [[
  %s = 5
  %s = %s + 1
  return function () return %s - %s end
]],
      var1,
      var2,
      var1,
      var1,
      var2
    )
    local fn = load(prog)
    assert.NotNil(fn)
    local diff = fn()
    assert.Eq(_G[var1], 5)
    assert.Eq(_G[var2], 6)
    assert.Eq(diff(), -1)
    _G[var1], _G[var2] = nil
  end)

  it("escapes", function()
    assert.Eq(
      "\n\t",
      [[

	]]
    )
    assert.Eq(
      [[

 $debug]],
      "\n $debug"
    )
    assert.NotEq([[ [ ]], [[ ] ]])
  end)

  it("longstrings", function()
    local b =
      "001234567890123456789012345678901234567891234567890123456789012345678901234567890012345678901234567890123456789012345678912345678901234567890123456789012345678900123456789012345678901234567890123456789123456789012345678901234567890123456789001234567890123456789012345678901234567891234567890123456789012345678901234567890012345678901234567890123456789012345678912345678901234567890123456789012345678900123456789012345678901234567890123456789123456789012345678901234567890123456789001234567890123456789012345678901234567891234567890123456789012345678901234567890012345678901234567890123456789012345678912345678901234567890123456789012345678900123456789012345678901234567890123456789123456789012345678901234567890123456789001234567890123456789012345678901234567891234567890123456789012345678901234567890012345678901234567890123456789012345678912345678901234567890123456789012345678900123456789012345678901234567890123456789123456789012345678901234567890123456789"
    assert.Eq(960, string.len(b))
    local prog = [=[

local a1 = [["this is a 'string' with several 'quotes'"]]
local a2 = "'quotes'"

assert(string.find(a1, a2) == 34)

a1 = [==[temp = [[an arbitrary value]]; ]==]
assert(load(a1))()
assert(temp == 'an arbitrary value')
_G.temp = nil
-- long strings --
local b = "001234567890123456789012345678901234567891234567890123456789012345678901234567890012345678901234567890123456789012345678912345678901234567890123456789012345678900123456789012345678901234567890123456789123456789012345678901234567890123456789001234567890123456789012345678901234567891234567890123456789012345678901234567890012345678901234567890123456789012345678912345678901234567890123456789012345678900123456789012345678901234567890123456789123456789012345678901234567890123456789001234567890123456789012345678901234567891234567890123456789012345678901234567890012345678901234567890123456789012345678912345678901234567890123456789012345678900123456789012345678901234567890123456789123456789012345678901234567890123456789001234567890123456789012345678901234567891234567890123456789012345678901234567890012345678901234567890123456789012345678912345678901234567890123456789012345678900123456789012345678901234567890123456789123456789012345678901234567890123456789"
assert(string.len(b) == 960)

local a = [[00123456789012345678901234567890123456789123456789012345678901234567890123456789
00123456789012345678901234567890123456789123456789012345678901234567890123456789
00123456789012345678901234567890123456789123456789012345678901234567890123456789
00123456789012345678901234567890123456789123456789012345678901234567890123456789
00123456789012345678901234567890123456789123456789012345678901234567890123456789
00123456789012345678901234567890123456789123456789012345678901234567890123456789
00123456789012345678901234567890123456789123456789012345678901234567890123456789
00123456789012345678901234567890123456789123456789012345678901234567890123456789
00123456789012345678901234567890123456789123456789012345678901234567890123456789
00123456789012345678901234567890123456789123456789012345678901234567890123456789
00123456789012345678901234567890123456789123456789012345678901234567890123456789
00123456789012345678901234567890123456789123456789012345678901234567890123456789
00123456789012345678901234567890123456789123456789012345678901234567890123456789
00123456789012345678901234567890123456789123456789012345678901234567890123456789
00123456789012345678901234567890123456789123456789012345678901234567890123456789
00123456789012345678901234567890123456789123456789012345678901234567890123456789
00123456789012345678901234567890123456789123456789012345678901234567890123456789
00123456789012345678901234567890123456789123456789012345678901234567890123456789
00123456789012345678901234567890123456789123456789012345678901234567890123456789
00123456789012345678901234567890123456789123456789012345678901234567890123456789
00123456789012345678901234567890123456789123456789012345678901234567890123456789
00123456789012345678901234567890123456789123456789012345678901234567890123456789
00123456789012345678901234567890123456789123456789012345678901234567890123456789
]]
assert(string.len(a) == 1863)
assert(string.sub(a, 1, 40) == string.sub(b, 1, 40))
x = 1
]=]

    _G.x = nil
    load(prog)()
    assert.True(x)
    _G.x = nil

    do -- reuse of long strings
      -- get the address of a string
      local function getadd(s) return string.format("%p", s) end

      local s1 <const> = "01234567890123456789012345678901234567890123456789"
      local s2 <const> = "01234567890123456789012345678901234567890123456789"
      local s3 = "01234567890123456789012345678901234567890123456789"
      local function foo() return s1 end
      local function foo1() return s3 end
      local function foo2() return "01234567890123456789012345678901234567890123456789" end
      local a1 = getadd(s1)
      assert(a1 == getadd(s2))
      assert(a1 == getadd(foo()))
      assert(a1 == getadd(foo1()))
      assert(a1 == getadd(foo2()))

      local prefix = "0123456789"
      local sd = prefix .. "0123456789012345678901234567890123456789"
      assert(sd == s1 and getadd(sd) ~= a1)
    end
  end)

  it("comments", function()
    assert.Eq([==[]=]==], "]=")
    assert.Eq([==[[===[[=[]]=][====[]]===]===]==], "[===[[=[]]=][====[]]===]===")
    assert.Eq([====[[===[[=[]]=][====[]]===]===]====], "[===[[=[]]=][====[]]===]===")
    assert.Eq([=[]]]]]]]]]=], "]]]]]]]]")

    local x = { "=", "[", "]", "\n" }
    local len = 4
    local function gen(c, n)
      if n == 0 then
        coroutine.yield(c)
      else
        for _, a in pairs(x) do
          gen(c .. a, n - 1)
        end
      end
    end

    for s in coroutine.wrap(function() gen("", len) end) do
      assert.Eq(s, load("return [====[\n" .. s .. "]====]", "")())
    end
  end)

  it("decimal point", function()
    assert.Eq(tonumber("  -.4  "), -0.4)
    assert.Eq(tonumber("  +0x.41  "), 0X0.41)
    assert.Nil(load("a = (3,4)"))
    assert.Eq(load("return 3.4")(), 3.4)
    assert.Eq(load("return .4,3")(), 0.4)
    assert.Eq(load("return 4.")(), 4.)
    assert.Eq(load("return 4.+.5")(), 4.5)
    assert.Eq(" 0x.1 " + " 0x.1" + "-0X.1\t", 0x0.1)
    assert.Nil(tonumber("inf"))
    assert.Nil(tonumber("NAN"))
    assert.Eq(load(string.format("return %q", 4.51))(), 4.51)
    assert.SyntaxError("return 4.5.", "'4.5.'")
  end)

  it("line ends", function()
    local s = "a string with \r and \n and \r\n and \n\r"
    local c = string.format("return %q", s)
    assert.Eq(load(c)(), s)
  end)

  it("errors", function()
    assert.Nil(load("a = 'non-ending string"))
    assert.Nil(load("a = 'non-ending string\n'"))
    assert.Nil(load("a = '\\345'"))
    assert.Nil(load("a = [=x]"))
  end)

  it("malformed number", function()
    assert.SyntaxError("0xe-", "unexpected symbol")
    assert.SyntaxError("0xep-p", "malformed number")
    assert.SyntaxError("1print()", "malformed number")
  end)

  it("table parenthesized last item truncates", function()
    local function three() return 1, 2, 3 end
    local function pack(...) return { (...) } end

    assert.Eq(1, #{ (three()) })
    assert.Eq(2, #{ 0, (three()) })
    assert.Eq(4, #{ 0, three() })
    assert.Eq(1, #pack(1, 2, 3))
  end)
end)
