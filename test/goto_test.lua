describe("goto", function()
  it("cannot see label inside block", function()
    assert.SyntaxError([[ goto l1; do ::l1:: end ]], "label 'l1'")
    assert.SyntaxError([[ do ::l1:: end goto l1; ]], "label 'l1'")
  end)

  it("repeated label", function()
    assert.SyntaxError([[ ::l1:: ::l1:: ]], "label 'l1' already defined on line 1")
    assert.SyntaxError([[ ::l1:: do ::l1:: end]], "label 'l1' already defined on line 1")
  end)

  it("undefined label", function() assert.SyntaxError([[ goto l1; local aa ::l1:: ::l2:: print(3) ]], "local 'aa'") end)

  it(
    "jump over var def",
    function() assert.SyntaxError([[ do local bb, cc; goto l1; end; local aa; ::l1:: print(3) ]], "local 'aa'") end
  )

  it("jump into block", function()
    assert.SyntaxError([[ do ::l1:: end goto l1 ]], "label 'l1'")
    assert.SyntaxError([[ goto l1 do ::l1:: end ]], "label 'l1'")
  end)

  it(
    "jump inside repeat with variables",
    function()
      assert.SyntaxError(
        [[
   repeat
     if x then goto cont end
     local xuxu = 10
     ::cont::
   until xuxu < x
 ]],
        "local 'xuxu'"
      )
    end
  )

  it("simple goto", function()
    local x
    do
      local y = 12
      goto l1
      ::l2::
      x = x + 1
      goto l3
      ::l1::
      x = y
      goto l2
    end
    ::l3::
    ::l3_1::
    assert.Eq(x, 13)
  end)

  it("long labels", function()
    local prog = [[
    local a = 1
    goto l%sa; a = a + 1
   ::l%sa:: a = a + 10
    goto l%sb; a = a + 2
   ::l%sb:: a = a + 20
    return a
  ]]
    local label = string.rep("0123456789", 40)
    prog = string.format(prog, label, label, label, label)
    assert.Eq(load(prog)(), 31)
  end)

  it("jump over lcl decl to end", function()
    goto l1
    local a = 23
    local x = a + 1
    ::l1::
  end)

  it("out of while", function()
    local x = 13
    while true do
      goto l4
      goto l1 -- ok to jump over local dec. to end of block
      goto l1 -- multiple uses of same label
      x = 45
      ::l1::
    end
    ::l4::
    assert.Eq(x, 13)
  end)

  it("jump inside if block", function()
    if true then
      goto l1 -- ok to jump over local dec. to end of block
      error("should not be here")
      goto l2 -- ok to jump over local dec. to end of block
      local x
      ::l1::
      ::l2::
    else
    end
  end)

  it("jump inside fn", function()
    local function foo()
      local a = {}
      goto l3
      ::l1::
      a[#a + 1] = 1
      goto l2
      ::l2::
      a[#a + 1] = 2
      goto l5
      ::l3::
      ::l3a::
      a[#a + 1] = 3
      goto l1
      ::l4::
      a[#a + 1] = 4
      goto l6
      ::l5::
      a[#a + 1] = 5
      goto l4
      ::l6::
      assert.Eq(a[1], 3)
      assert.Eq(a[2], 1)
      assert.Eq(a[3], 2)
      assert.Eq(a[4], 5)
      assert.Eq(a[5], 4)
      if not a[6] then
        a[6] = true
        goto l3a
      end -- do it twice
    end

    ::l6::
    foo()
  end)

  it("jump set nil", function()
    local x
    ::L1::
    local y -- cannot join this SETNIL with previous one
    assert.Nil(y)
    y = true
    if x == nil then
      x = 1
      goto L1
    else
      x = x + 1
    end
    assert.Eq(x, 2)
    assert.True(y)
  end)

  it("lua bug", function()
    local first = true
    local a = false
    if true then
      goto LBL
      ::loop::
      a = true
      ::LBL::
      if first then
        first = false
        goto loop
      end
    end
    assert.True(a)
  end)

  it("infinite loops", function()
    do -- compiling infinite loops
      goto escape -- do not run the infinite loops
      ::a::
      goto a
      ::b::
      goto c
      ::c::
      goto b
    end
    ::escape::
  end)

  it("if block optimization", function()
    local function testG(a)
      if a == 1 then
        goto l1
        error("should never be here!")
      elseif a == 2 then
        goto l2
      elseif a == 3 then
        goto l3
      elseif a == 4 then
        goto l1 -- go to inside the block
        error("should never be here!")
        ::l1::
        a = a + 1 -- must go to 'if' end
      else
        goto l4
        ::l4a::
        a = a * 2
        goto l4b
        error("should never be here!")
        ::l4::
        goto l4a
        error("should never be here!")
        ::l4b::
      end
      do
        return a
      end
      ::l2::
      do
        return "2"
      end
      ::l3::
      do
        return "3"
      end
      ::l1::
      return "1"
    end

    assert.Eq(testG(1), "1")
    assert.Eq(testG(2), "2")
    assert.Eq(testG(3), "3")
    assert.Eq(testG(4), 5)
    assert.Eq(testG(5), 10)
  end)

  it("gotos with tbc", function()
    -- set 'var' and return an object that will reset 'var' when it goes out of scope
    local function newobj(var)
      _ENV[var] = true
      return setmetatable({}, {
        __close = function() _ENV[var] = nil end,
      })
    end

    goto L1

    ::L4::
    assert.Nil(X)
    goto L5 -- varX dead here

    ::L1::
    local varX <close> = newobj("X")
    assert.True(X)
    goto L2 -- varX alive here

    ::L3::
    assert.True(X)
    goto L4 -- varX dead here

    ::L2::
    assert.True(X)
    goto L3 -- varX alive here

    ::L5:: -- return
  end)
end)
