X = 1     -- Ok, global by default
do
	global Y -- voids the implicit initial declaration
	Y = 1   -- Ok, Y declared as global
	X = 1   -- ERROR, X not declared
end
X = 2
