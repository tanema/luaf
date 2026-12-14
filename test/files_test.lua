describe("files", function()
  local maxint = math.maxinteger

  -- withTmp calls fn with fresh temporary file names and removes them afterwards.
  local function withTmp(fn)
    local file, otherfile = os.tmpname(), os.tmpname()
    local ok, err = pcall(fn, file, otherfile)
    io.input(io.stdin)
    io.output(io.stdout)
    os.remove(file)
    os.remove(otherfile)
    if not ok then error(err, 0) end
  end

  local function writeFile(name, content)
    local f = assert(io.open(name, "w"))
    f:write(content)
    assert(f:close())
  end

  it("standard files", function()
    assert.IsString(os.getenv("PATH"))
    assert.Eq(io.stdin, io.input(io.stdin))
    assert.False(pcall(io.input, "non-existent-file"))
    assert.Eq(io.stdout, io.output(io.stdout))
  end)

  it("cannot close standard files", function()
    assert.False(io.close(io.stdin))
    assert.False(io.stdout:close())
    assert.False(io.stderr:close())
    assert.Error(io.stdin.close, "got no value")
  end)

  it("file types", function()
    assert.Eq("userdata", type(io.input()))
    assert.Eq("file", io.type(io.output()))
    assert.Eq("userdata", type(io.stdin))
    assert.Eq("file", io.type(io.stderr))
    assert.Nil(io.type(8))
    assert.Nil(io.type(setmetatable({}, {})))
    assert.Eq("FILE*", getmetatable(io.input()).__name)
  end)

  it("open failures", function()
    local a, b, c = io.open("xuxu_nao_existe")
    assert.Nil(a)
    assert.IsString(b)
    assert.IsNumber(c)
    a, b, c = io.open("/a/b/c/d", "w")
    assert.Nil(a)
    assert.IsString(b)
    assert.IsNumber(c)
  end)

  it("invalid modes", function()
    withTmp(function(file)
      writeFile(file, "")
      for _, mode in ipairs({ "rw", "rb+", "r+bk", "", "+", "b" }) do
        assert.Error(function() io.open(file, mode) end, "invalid mode")
      end
      assert(io.open(file, "r+b")):close()
      assert(io.open(file, "r+")):close()
      assert(io.open(file, "rb")):close()
      assert.Error(function() load("", "", "B") end, "invalid mode")
    end)
  end)

  it("missing file", function()
    withTmp(function(file)
      os.remove(file)
      assert.Nil(loadfile(file))
      assert.False(pcall(dofile, file))
      assert.Nil(io.open(file))
    end)
  end)

  it("seek and write", function()
    withTmp(function(file)
      io.output(file)
      assert.NotEq(io.stdout, io.output())
      assert.Eq(0, io.output():seek())
      assert.Eq(string.len("alo alo"), io.write("alo alo"):seek())
      assert.Eq(string.len("alo alo") - 3, io.output():seek("cur", -3))
      assert.True(io.write("joao"))
      assert.Eq(string.len("alo joao"), io.output():seek("end"))
      assert.Eq(0, io.output():seek("set"))
      assert.True(io.write('"alo"', "{a}\n", "second line\n", "third line \n"))
      assert.True(io.write("Xfourth_line"))
      io.output():close()
      io.output(io.stdout)
      assert.Eq(io.stdin, io.input())
      assert.True(rawequal(io.output(), io.stdout))
    end)
  end)

  it("rename and append", function()
    withTmp(function(file, otherfile)
      writeFile(file, "x")
      assert.True(os.rename(file, otherfile))
      assert.Nil(os.rename(file, otherfile))
      io.output(io.open(otherfile, "ab"))
      assert.True(io.write("\n\n\t\t  ", 3450, "\n"))
      io.close()
      local f = assert(io.open(otherfile))
      assert.Eq("x\n\n\t\t  3450\n", f:read("a"))
      f:close()
    end)
  end)

  it("close file by scope", function()
    withTmp(function(file)
      local F = nil
      do
        local f <close> = assert(io.open(file, "w"))
        F = f
      end
      assert.Eq("file (closed)", tostring(F))
    end)
  end)

  it("reading numbers", function()
    withTmp(function(file)
      do
        local f <close> = assert(io.open(file, "w"))
        f:write(maxint, "\n")
        f:write(string.format("0X%x\n", maxint))
        f:write("0xABCp-3", "\n")
        f:write(0, "\n")
        f:write(-maxint, "\n")
        f:write(string.format("0x%X\n", -maxint))
        f:write("-0xABCp-3", "\n")
      end
      local f <close> = assert(io.open(file, "r"))
      assert.Eq(maxint, f:read("n"))
      assert.Eq(maxint, f:read("n"))
      assert.Eq(0xABCp-3, f:read("n"))
      assert.Eq(0, f:read("n"))
      assert.Eq(-maxint, f:read("*n"))
      assert.Eq(-maxint, f:read("n"))
      assert.Eq(-0xABCp-3, f:read("*n"))
    end)
  end)

  it("read multiple formats", function()
    withTmp(function(file)
      writeFile(file, "a line\nanother line\n1234\n3.45\none\ntwo\nthree\n")
      local f = assert(io.open(file, "r"))
      assert.Eq({ "a line", "another line\n", 1234, 3.45 }, { f:read("l", "L", "n", "n") })
      assert(f:close())
      f = assert(io.open(file, "r"))
      assert.Eq(
        { "a line\n", "another line", 1234, 3.45, "\n", "one", "two" },
        { f:read(7, "l", "n", "n", 1, "l", "l") }
      )
      assert(f:close())
      f = assert(io.open(file, "r"))
      local l1, n1 = f:read("l", "n", "n", "l")
      assert.Eq("a line", l1)
      assert.Nil(n1)
      assert(f:close())
    end)
  end)

  it("yield during dofile", function()
    withTmp(function(file)
      writeFile(file, "local x, z = coroutine.yield(10)\nlocal y = coroutine.yield(20)\nreturn x + y * z\n")
      local f = coroutine.wrap(dofile)
      assert.Eq(10, f(file))
      assert.Eq(20, f(100, 101))
      assert.Eq(100 + 200 * 101, f(200))
    end)
  end)

  it("number termination", function()
    withTmp(function(file)
      local f = assert(io.open(file, "w"))
      f:write("-12.3-\t-0xffff+  .3|5.E-3X  +234e+13E 0xDEADBEEFDEADBEEFx\n0x1.13Ap+3e\n")
      f:write("1234")
      for _ = 1, 1000 do
        f:write("0")
      end
      f:write("\n")
      f:write(".e+\t0.e;\t--;  0xX;\n")
      assert(f:close())

      f = assert(io.open(file, "r"))
      assert.Eq(-12.3, f:read("n"))
      assert.Eq("-", f:read(1))
      assert.Eq(-0xffff, f:read("n"))
      assert.Eq("+ ", f:read(2))
      assert.Eq(0.3, f:read("n"))
      assert.Eq("|", f:read(1))
      assert.Eq(5e-3, f:read("n"))
      assert.Eq("X", f:read(1))
      assert.Eq(234e13, f:read("n"))
      assert.Eq("E", f:read(1))
      assert.Eq(0xDEADBEEFDEADBEEF, f:read("n"))
      assert.Eq("x\n", f:read(2))
      assert.Eq(0x1.13aP3, f:read("n"))
      assert.Eq("e", f:read(1))

      assert.Nil(f:read("n")) -- too long number fails
      assert.True(string.find(f:read("L"), "^00*\n$"))

      assert.Nil(f:read("n"))
      assert.Eq("e+", f:read(2))
      assert.Nil(f:read("n"))
      assert.Eq(";", f:read(1))
      assert.Nil(f:read("n"))
      assert.Eq("-;", f:read(2))
      assert.Nil(f:read("n"))
      assert.Eq("X", f:read(1))
      assert.Nil(f:read("n"))
      assert.Eq(";", f:read(1))
      assert.Nil(f:read("n"))
      assert.Nil(f:read(0)) -- end of file
      assert(f:close())
    end)
  end)

  it("line iterators", function()
    withTmp(function(file, otherfile)
      writeFile(file, "1\n2\n3\n4\n5\n6\n")
      assert.False(pcall(io.lines, "non-existent-file"))
      local n = 0
      local f = io.lines(file)
      while f() do
        n = n + 1
      end
      assert.Eq(6, n)
      assert.Error(f, "file is already closed")
      assert.Error(f, "file is already closed")

      io.output(otherfile)
      n = 0
      for l in io.lines(file) do
        io.write(l, "\n")
        n = n + 1
      end
      io.close()
      assert.Eq(6, n)

      local g = assert(io.open(otherfile))
      assert.Eq("file", io.type(g))
      io.output(file)
      assert.Nil(io.output():read())
      n = 0
      for l in g:lines() do
        io.write(l, "\n")
        n = n + 1
      end
      assert.Eq("file ", tostring(g):sub(1, 5))
      assert.True(g:close())
      io.close()
      assert.Eq(6, n)
      assert.Error(function() io.close(g) end, "closed file")
      assert.Eq("file (closed)", tostring(g))
      assert.Eq("closed file", io.type(g))

      io.input(file)
      local h = io.open(otherfile):lines()
      n = 0
      for l in io.lines() do
        assert.Eq(h(), l)
        n = n + 1
      end
      assert.Eq(6, n)
    end)
  end)

  it("lines argument limit", function()
    withTmp(function(file)
      writeFile(file, string.rep("a", 300) .. "\n")
      local fmts = {}
      for i = 1, 250 do
        fmts[i] = 1
      end
      local res = { io.lines(file, table.unpack(fmts))() }
      assert.Eq(250, #res)
      assert.Eq("a", res[1])
      assert.Eq("a", res[#res])
      fmts[#fmts + 1] = 1
      assert.Error(function() io.lines(file, table.unpack(fmts)) end, "too many arguments")
    end)
  end)

  it("read formats", function()
    withTmp(function(file)
      writeFile(file, '"alo"{a}\nsecond line\nthird line \nXfourth_line\n\n3450\n')
      io.input(file)
      local a, b, c = io.input():write("xuxu")
      assert.Nil(a)
      assert.IsString(b)
      assert.IsNumber(c)
      assert.Error(function() io.read("x") end, "invalid format")
      assert.Eq("", io.read(0)) -- not eof
      assert.Eq('"alo"', io.read(5, "l"))
      assert.Eq("", io.read(0))
      assert.Eq("second line", io.read())
      local x = io.input():seek()
      assert.Eq("third line ", io.read())
      assert.True(io.input():seek("set", x))
      assert.Eq("third line \n", io.read("L"))
      assert.Eq("X", io.read(1))
      assert.Eq("fourth_line", io.read(string.len("fourth_line")))
      assert.True(io.input():seek("cur", -string.len("fourth_line")))
      assert.Eq("fourth_line", io.read())
      assert.Eq("", io.read()) -- empty line
      assert.Eq(3450, io.read("n"))
      assert.Eq("\n", io.read(1))
      assert.Nil(io.read(0)) -- end of file
      assert.Nil(io.read(1))
      assert.Nil(io.read(30000))
      assert.Eq(1, select("#", io.read(1)))
      assert.Nil(io.read())
      assert.Nil(io.read("n"))
      assert.Eq("", io.read("a")) -- end of file (OK for 'a')
      assert.Eq("", io.read("a"))
      io.close(io.input())
      assert.Error(io.read, " input file is closed")
    end)
  end)

  it("large write and append read", function()
    withTmp(function(file)
      local s = "0123456789"
      for _ = 1, 10 do
        s = s .. s
      end
      assert.Eq(10 * 2 ^ 10, string.len(s))

      io.output(file)
      io.write("alo"):write("\n")
      io.close()
      assert.Error(io.write, " output file is closed")
      local f = io.open(file, "a+b")
      io.output(f)
      assert.True(io.write(" " .. s .. " "))
      assert.True(io.write(";", "end of file\n"))
      f:flush()
      io.flush()
      f:close()

      io.input(file)
      assert.Eq("alo", io.read())
      assert.Eq(" ", io.read(1))
      assert.Eq(s, io.read(string.len(s)))
      assert.Eq(" ", io.read(1))
      assert.NotNil(io.read(0))
      assert.Eq(";end of file\n", io.read("a"))
      assert.Nil(io.read(0))
      assert.True(io.close(io.input()))
    end)
  end)

  it("read write errors", function()
    withTmp(function(file)
      local function ismsg(m) return type(m) == "string" and not tonumber(m) end
      local f = io.open(file, "w")
      local r, m, c = f:read()
      assert.Nil(r)
      assert.True(ismsg(m))
      assert.IsNumber(c)
      assert(f:close())
      f = io.open(file, "r")
      r, m, c = f:write("whatever")
      assert.Nil(r)
      assert.True(ismsg(m))
      assert.IsNumber(c)
      assert(f:close())
      f = io.open(file, "w")
      r, m = pcall(f:lines())
      assert.False(r)
      assert.True(ismsg(m))
      assert(f:close())
    end)
  end)

  it("line format l", function()
    withTmp(function(file)
      io.output(file)
      io.write("\n\nline\nother"):close()
      io.input(file)
      assert.Eq("\n", io.read("L"))
      assert.Eq("\n", io.read("L"))
      assert.Eq("line\n", io.read("L"))
      assert.Eq("other", io.read("L"))
      assert.Nil(io.read("L"))
      io.input():close()

      local f = assert(io.open(file))
      local s = ""
      for l in f:lines("L") do
        s = s .. l
      end
      assert.Eq("\n\nline\nother", s)
      f:close()

      io.input(file)
      s = ""
      for l in io.lines(nil, "L") do
        s = s .. l
      end
      assert.Eq("\n\nline\nother", s)
      io.input():close()

      s = ""
      for l in io.lines(file, "L") do
        s = s .. l
      end
      assert.Eq("\n\nline\nother", s)

      s = ""
      for l in io.lines(file, "l") do
        s = s .. l
      end
      assert.Eq("lineother", s)
    end)
  end)

  it("load from lines", function()
    withTmp(function(file)
      io.output(file)
      io.write("a = 10 + 34\na = 2*a\na = -a\n"):close()
      local env = {}
      assert(load(io.lines(file, "L"), nil, nil, env))()
      assert.Eq(-((10 + 34) * 2), env.a)
    end)
  end)

  it("lines closes on break and error", function()
    withTmp(function(file)
      writeFile(file, "a\nb\n")
      local count = 0
      for _ in io.lines(file) do
        count = count + 1
        break
      end
      assert.Eq(1, count)
      assert.False(pcall(function()
        for _ in io.lines(file) do
          error("exit loop")
        end
      end))
    end)
  end)

  it("lines with multiple formats", function()
    withTmp(function(file)
      io.output(file)
      io.write("0123456789\n"):close()
      for a, b in io.lines(file, 1, 1) do
        if a == "\n" then
          assert.Nil(b)
        else
          assert.Eq(tonumber(a), tonumber(b) - 1)
        end
      end
      for a, b, c in io.lines(file, 1, 2, "a") do
        assert.Eq({ "0", "12", "3456789\n" }, { a, b, c })
      end
      for a, b, c in io.lines(file, "a", 0, 1) do
        if a == "" then break end
        assert.Eq({ "0123456789\n" }, { a, b, c })
      end

      io.output(file)
      io.write("00\n10\n20\n30\n40\n"):close()
      for a, b in io.lines(file, "n", "n") do
        if a == 40 then
          assert.Nil(b)
        else
          assert.Eq(a, b - 10)
        end
      end
    end)
  end)

  it("load from line chunks", function()
    withTmp(function(file)
      io.output(file)
      io.write("local y\n= X\nX =\nX *\n2 +\nX;\nX =\nX\n-                                   y;\n"):close()
      _G.X = 1
      assert.Nil(load((io.lines(file))))
      load((io.lines(file, "L")))()
      assert.Eq(2, _G.X)
      load((io.lines(file, 1)))()
      assert.Eq(4, _G.X)
      load((io.lines(file, 3)))()
      assert.Eq(8, _G.X)
      _G.X = nil
    end)
  end)

  it("quoted format round trip", function()
    withTmp(function(file, otherfile)
      local x1 = "string\n\n\\com \"\"''coisas [[estranhas]] ]]'"
      io.output(file)
      assert.True(io.write(string.format("X2 = %q\n-- comment without ending EOS", x1)))
      io.close()
      assert(loadfile(file))()
      assert.Eq(x1, _G.X2)
      _G.X2 = nil
      assert.True(os.remove(file))
      assert.Nil(os.remove(file))
      os.remove(otherfile) -- os.tmpname creates the file like mkstemp
      assert.Nil(os.remove(otherfile))
    end)
  end)

  it("loadfile", function()
    withTmp(function(file)
      local function testloadfile(s, expres)
        io.output(file)
        if s then io.write(s) end
        io.close()
        local res = assert(loadfile(file))()
        assert.Eq(expres, res)
      end
      testloadfile(nil, nil)
      testloadfile("# a non-ending comment", nil)
      testloadfile("\xEF\xBB\xBF# some comment\nreturn 234", 234)
      testloadfile("\xEF\xBB\xBFreturn 239", 239)
      testloadfile("\xEF\xBB\xBF", nil)
      testloadfile("# a comment\nreturn require'debug'.getinfo(1).currentline", 2)
    end)
  end)

  it("load binary file", function()
    withTmp(function(file)
      io.output(io.open(file, "wb"))
      assert.True(io.write(string.dump(function() return 10, "\0alo\255", "hi" end)))
      io.close()
      assert.Eq({ 10, "\0alo\255", "hi" }, { assert(loadfile(file))() })

      io.output(io.open(file, "wb"))
      assert.True(io.write(string.dump(function() return 1 end)))
      io.close()
      local f = assert(loadfile(file, "b", {}))
      assert.Eq("function", type(f))
      assert.Eq(1, f())

      io.output(io.open(file, "wb"))
      assert.True(io.write("#this is a comment for a binary file\0\n", string.dump(function() return 20, "\0\0\0" end)))
      io.close()
      assert.Eq({ 20, "\0\0\0" }, { assert(loadfile(file))() })
    end)
  end)

  it("loadfile with env", function()
    withTmp(function(file)
      writeFile(file, "if (...) then a = 15; return b, c, d\nelse return _ENV\nend\n")
      local env = { b = 12, c = "xuxu", d = print }
      local f = assert(loadfile(file, "t", env))
      local b, c, d = f(1)
      assert.Eq(15, env.a)
      assert.Eq(12, b)
      assert.Eq(env.c, c)
      assert.Eq(print, d)
      assert.Eq(env, f())
      f = assert(loadfile(file, "t", nil))
      assert.Nil(f())
      f = assert(loadfile(file))
      assert.Eq(_G, f())
    end)
  end)

  it("loadfile modes", function()
    withTmp(function(file)
      io.open(file, "w"):write("return 10"):close()
      local s, m = loadfile(file, "b")
      assert.Nil(s)
      assert.Contains(m, "a text chunk")
      io.open(file, "w"):write("\27 return 10"):close()
      s, m = loadfile(file, "t")
      assert.Nil(s)
      assert.Contains(m, "a binary chunk")
    end)
  end)

  it("two file handles", function()
    withTmp(function(file, otherfile)
      io.output(file)
      assert.True(io.write("qualquer coisa\n"))
      assert.True(io.write("mais qualquer coisa"))
      io.close()
      assert.True(io.output(assert(io.open(otherfile, "wb"))):write("outra coisa\0\1\3\0\0\0\0\255\0"):close())

      local filehandle = assert(io.open(file, "r+"))
      local otherfilehandle = assert(io.open(otherfile, "rb"))
      assert.NotEq(filehandle, otherfilehandle)
      assert.Eq("userdata", type(filehandle))
      assert.Eq("qualquer coisa", filehandle:read("l"))
      io.input(otherfilehandle)
      assert.Eq("outra coisa", io.read(string.len("outra coisa")))
      assert.Eq("mais qualquer coisa", filehandle:read("l"))
      filehandle:close()
      assert.Eq("userdata", type(filehandle))
      io.input(otherfilehandle)
      assert.Eq("\0\1\3\0", io.read(4))
      assert.Eq("\0\0\0", io.read(3))
      assert.Eq("", io.read(0)) -- 255 is not eof
      assert.Eq("\255", io.read(1))
      assert.Eq("\0", io.read("a"))
      assert.Nil(io.read(0))
      assert.Eq(otherfilehandle, io.input())
      otherfilehandle:close()
    end)
  end)

  it("mixed read formats", function()
    withTmp(function(file)
      io.output(file)
      io.write(" 123.4\t-56e-2  not a number\nsecond line\nthird line\n\nand the rest of the file\n"):close()
      io.input(file)
      local _, a, b, c, d, e, h, __ = io.read(1, "n", "n", "l", "l", "l", "a", 10)
      assert.True(io.close(io.input()))
      assert.Eq(" ", _)
      assert.Nil(__)
      assert.Eq(123.4, a)
      assert.Eq(-56e-2, b)
      assert.Eq("  not a number", c) -- the look-ahead after a number is put back
      assert.Eq("second line", d)
      assert.Eq("third line", e)
      assert.Eq("\nand the rest of the file\n", h)
    end)
  end)

  it("buffering", function()
    withTmp(function(file)
      local f = assert(io.open(file, "w"))
      local fr = assert(io.open(file, "r"))
      assert.True(f:setvbuf("full", 2000))
      f:write("x")
      assert.Eq("", fr:read("all")) -- full buffer; output not written yet
      f:close()
      fr:seek("set")
      assert.Eq("x", fr:read("all")) -- `close' flushes it
      f = assert(io.open(file, "w"))
      assert.True(f:setvbuf("no"))
      f:write("x")
      fr:seek("set")
      assert.Eq("x", fr:read("all")) -- no buffer; output is ready
      f:close()
      f = assert(io.open(file, "a"))
      assert.True(f:setvbuf("line"))
      f:write("x")
      fr:seek("set", 1)
      assert.Eq("", fr:read("all")) -- line buffer; no output without `\n'
      f:write("a\n"):seek("set", 1)
      assert.Eq("xa\n", fr:read("all")) -- now we have a whole line
      f:close()
      fr:close()
    end)
  end)

  it("large files", function()
    withTmp(function(file)
      io.output(file)
      for _ = 1, 5001 do
        io.write("0123456789123")
      end
      io.write("\n12346"):close()
      io.input(file)
      local x = io.read("a")
      io.input():seek("set", 0)
      local y = io.read(30001) .. io.read(1005) .. io.read(0) .. io.read(1) .. io.read(100003)
      assert.Eq(x, y)
      assert.Eq(5001 * 13 + 6, string.len(x))
      io.input():seek("set", 0)
      y = io.read() -- huge line
      assert.Eq(x, y .. "\n" .. io.read())
      assert.Nil(io.read())
      io.close(io.input())
    end)
  end)

  it("popen", function()
    assert.Error(function() io.popen("cat", "") end, "invalid mode")
    assert.Error(function() io.popen("cat", "r+") end, "invalid mode")
    assert.Error(function() io.popen("cat", "rw") end, "invalid mode")
    withTmp(function(file)
      local f = assert(io.popen("cat - > " .. file, "w"))
      f:write("a line")
      assert.True(f:close())
      f = assert(io.popen("cat - < " .. file, "r"))
      assert.Eq("a line", f:read("a"))
      assert.True(f:close())
    end)
  end)

  it("execute status", function()
    local tests = {
      { "ls > /dev/null", "ok" },
      { "not-to-be-found-command", "exit" },
      { "exit 3", "exit", 3 },
      { "exit 129", "exit", 129 },
      { "kill -s HUP $$", "signal", 1 },
      { "kill -s KILL $$", "signal", 9 },
      { "sh -c 'kill -s HUP $$'", "exit" },
    }
    for _, v in ipairs(tests) do
      -- silence the shell, it reports commands killed by a signal
      local cmd = "exec 2>/dev/null; " .. v[1]
      local x, y, z = io.popen(cmd):close()
      local x1, y1, z1 = os.execute(cmd)
      assert.Eq({ x, y, z }, { x1, y1, z1 }, v[1])
      if v[2] == "ok" then
        assert.Eq({ true, "exit", 0 }, { x, y, z }, v[1])
      else
        assert.Nil(x, v[1])
        assert.Eq(v[2], y, v[1])
        assert.True((v[3] == nil and z > 0) or v[3] == z, v[1])
      end
    end
  end)

  it("tmpfile", function()
    local f = io.tmpfile()
    assert.Eq("file", io.type(f))
    f:write("alo")
    f:seek("set")
    assert.Eq("alo", f:read("a"))
  end)

  it("date formats", function()
    assert.Eq("", os.date(""))
    assert.Eq("", os.date("!"))
    assert.Eq("\0\0", os.date("\0\0"))
    assert.Eq("\0\0", os.date("!\0\0"))
    local x = string.rep("a", 10000)
    assert.Eq(x, os.date(x))
    local tm = os.time()
    assert.Eq(string.rep(os.date("%d", tm), 1000), os.date(string.rep("%d", 1000), tm))
    assert.Eq(string.rep("%", 100), os.date(string.rep("%", 200)))
  end)

  it("date table round trip", function()
    local function checkDateTable(tm)
      _G.D = os.date("*t", tm)
      assert.Eq(tm, os.time(D))
      load(os.date(
        [[assert(D.year==%Y and D.month==%m and D.day==%d and
      D.hour==%H and D.min==%M and D.sec==%S and
      D.wday==%w+1 and D.yday==%j)]],
        tm
      ))()
      _G.D = nil
    end
    checkDateTable(os.time())
    checkDateTable(0)
    checkDateTable(1)
    checkDateTable(1000)
    checkDateTable(0x7fffffff)
    checkDateTable(0x80000000)
  end)

  it("date and time errors", function()
    for _, fmt in ipairs({ "%", "%9", "%O", "%E", "%Ea" }) do
      assert.Error(function() os.date(fmt) end, "invalid conversion specifier")
    end
    assert.Error(function() os.time({ year = 1000, month = 1, day = 1, hour = "x" }) end, "not an integer")
    assert.Error(function() os.time({ year = 1000, month = 1, day = 1, hour = 1.5 }) end, "not an integer")
    assert.Error(function() os.time({ hour = 12 }) end, "missing")
  end)

  it("posix modifiers and large dates", function()
    assert.IsString(os.date("%Ex"))
    assert.IsString(os.date("%Oy"))
    local t0 = os.time({ year = 1970, month = 1, day = 0 })
    local t1 = os.time({ year = 1970, month = 1, day = 0, sec = (1 << 31) - 1 })
    assert.Eq((1 << 31) - 1, t1 - t0)
    t0 = os.time({ year = 1970, month = 1, day = 1 })
    t1 = os.time({ year = 1970, month = 1, day = 1, sec = -(1 << 31) })
    assert.Eq(-(1 << 31), t1 - t0)
    assert.Error(function() os.time({ year = -maxint, month = 1, day = 1 }) end, "out%-of%-bound")
  end)

  it("daylight saving default", function()
    local D = os.date("*t")
    local tm = os.time(D)
    if D.isdst ~= nil then assert.IsType(D.isdst, "boolean") end
    D.isdst = nil
    assert.Eq(tm, os.time(D))
  end)

  it("difftime", function()
    local D = os.date("*t")
    local tm = os.time(D)
    D.year = D.year - 1
    local t1 = os.time(D)
    assert.True(math.abs(os.difftime(tm, t1) / (24 * 3600) - 365) < 2)

    tm = os.time()
    t1 = os.time(os.date("*t"))
    local diff = os.difftime(t1, tm)
    assert.True(0 <= diff and diff <= 1)
    diff = os.difftime(tm, t1)
    assert.True(-1 <= diff and diff <= 0)

    t1 = os.time({ year = 2000, month = 10, day = 1, hour = 23, min = 12 })
    local t2 = os.time({ year = 2000, month = 10, day = 1, hour = 23, min = 10, sec = 19 })
    assert.Eq(60 * 2 - 19, os.difftime(t1, t2))
  end)

  it("time normalizes fields", function()
    local tm = { year = 2005, month = 1, day = 1, hour = 1, min = 0, sec = -3602 }
    os.time(tm)
    assert.Eq(31, tm.day)
    assert.Eq(12, tm.month)
    assert.Eq(2004, tm.year)
    assert.Eq(23, tm.hour)
    assert.Eq(59, tm.min)
    assert.Eq(58, tm.sec)
    assert.Eq(366, tm.yday)
  end)

  it("date matches time", function()
    local s = os.date("%d %m %Y %H %M %S")
    local d, m, a, h, min, sec = string.match(s, "(%d+) (%d+) (%d+) (%d+) (%d+) (%d+)")
    assert.NotNil(tonumber(d) and tonumber(m) and tonumber(a) and tonumber(h) and tonumber(min) and tonumber(sec))
  end)

  it("write floats like printf", function()
    local f = io.tmpfile()
    f:write(2.0, " ", 1 / 3, " ", 1e100, " ", -0.0, " ", 3)
    f:seek("set")
    assert.Eq("2 0.33333333333333 1e+100 -0 3", f:read("a"))
    f:close()
  end)
end)
