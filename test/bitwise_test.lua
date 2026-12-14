describe("bitwise operators", function()
  it("supports basic bitwise operators", function()
    assert.Eq(~0, -1)
    assert.Eq(0x123456780, 0x12345678 << 4)
    assert.Eq(0x1234567800, 0x12345678 << 8)
    assert.Eq(0x01234567, 0x12345678 << -4)
    assert.Eq(0x00123456, 0x12345678 << -8)
    assert.Eq(0x1234567800000000, 0x12345678 << 32)
    assert.Eq(0, 0x12345678 << -32)
    assert.Eq(0x01234567, 0x12345678 >> 4)
    assert.Eq(0x00123456, 0x12345678 >> 8)
    assert.Eq(0, 0x12345678 >> 32)
    assert.Eq(0x1234567800000000, 0x12345678 >> -32)

    local a, b, c, d = 0xF0, 0xCC, 0xAA, 0xFD
    assert.Eq(0xF4, a | b ~ c & d)

    a, b, c, d = 0xF0.0, 0xCC.0, 0xAA.0, 0xFD.0
    assert.Eq(0xF4, a | b ~ c & d)

    a, b, c, d = 0xF0000000, 0xCC000000, 0xAA000000, 0xFD000000
    assert.Eq(0xF4000000, a | b ~ c & d)
    assert.Eq(~~a, a)
    assert.Eq(~a, -1 ~ a)
    assert.Eq(-d, ~d + 1)

    a, b, c, d = a << 32, b << 32, c << 32, d << 32
    assert.Eq(a | b ~ c & d, 0xF4000000 << 32)
    assert.Eq(~~a, a)
    assert.Eq(~a, -1 ~ a)
    assert.Eq(-d, ~d + 1)
    assert.Eq(0, (2 ^ 30 - 1) << 2 ^ 30)
    assert.Eq(0, (2 ^ 30 - 1) >> 2 ^ 30)
    assert.Eq(1 >> -3, 1 << 3)
    assert.Eq(1000 >> 5, 1000 << -5)
    assert.Eq(73 << 1, 146)
    assert.Eq(0xffffffff >> 19, 0x1fff)
    assert.Eq(10 | 19, 27)
  end)

  it("returns expected errors", function()
    assert.Error(function() return 4 & "a" end, "attempt to perform bitwise operation on a string value")
    assert.Error(function() return ~"a" end, "attempt to perform bitwise operation on a string value")
    assert.Error(
      function() return "0xffffffffffffffff.0" | 0 end,
      "attempt to perform bitwise operation on a string value"
    )
    assert.Error(
      function() return "0xffffffffffffffff\0" | 0 end,
      "attempt to perform bitwise operation on a string value"
    )
  end)
end)
