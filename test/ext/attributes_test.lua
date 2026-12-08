local t = require("internal.runtime.lib.test")
local attributeTests = {}

local function func2close(f)
	return setmetatable({}, { __close = f })
end

function attributeTests.testPrefixAttribute()
	local <const> a, b = 1, 2
	t.assert.Eq(3, a + b)
	t.assert.SyntaxError("local <const> a, b = 1, 2; b = 3", "attempt to assign to const variable 'b'")
	t.assert.SyntaxError("local <foo> a = 1", "unknown attribute 'foo'")
	local closed = {}
	do
		local <close> x = func2close(function() closed[#closed + 1] = "x" end)
	end
	t.assert.Eq({ "x" }, closed)
end

function attributeTests.testNameAttributeReplacesPrefix()
	local <close> a <const> = 1
	t.assert.Eq(1, a)
	local <const> b, c <close> = 1, nil
	t.assert.Eq(1, b)
	t.assert.SyntaxError("local <const> a, b <close> = 1, nil; b = 2", "attempt to assign to const variable 'b'")
	t.assert.SyntaxError("local <close> a, b <const> = nil, 1; a = 2", "attempt to assign to const variable 'a'")
end

function attributeTests.testMultipleToBeClosed()
	local msg = "multiple to-be-closed variables in local list"
	t.assert.SyntaxError("local <close> a, b = nil, nil", msg)
	t.assert.SyntaxError("local a <close>, b <close> = nil, nil", msg)
	t.assert.SyntaxError("local <close> a, b <close> = nil, nil", msg)
	t.assert.SyntaxError("const a <close>, b <close> = nil, nil", msg)
end

return attributeTests
