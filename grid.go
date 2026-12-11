package dualgrid

// Grid stores cells in column-major order.
type Grid struct {
	Width, Height int
	Cells         []TileType
}

// NewGrid returns a zero-filled grid of the given dimensions.
func NewGrid(width, height int) Grid {
	return Grid{Width: width, Height: height, Cells: make([]TileType, width*height)}
}

// NewGridWithValue returns a grid of the given dimensions filled with value.
func NewGridWithValue(width, height int, value TileType) Grid {
	cells := make([]TileType, width*height)
	if value != 0 {
		for i := range cells {
			cells[i] = value
		}
	}
	return Grid{Width: width, Height: height, Cells: cells}
}

// FillRect fills a rectangle whose top-left corner is x, y.
func (g *Grid) FillRect(x, y, w, h int, value TileType) {
	for dx := range w {
		for dy := range h {
			g.Cells[(x+dx)*g.Height+(y+dy)] = value
		}
	}
}

// OutlineRect draws the border of a rectangle whose top-left corner is x, y.
func (g *Grid) OutlineRect(x, y, w, h int, value TileType) {
	for dx := range w {
		g.Cells[(x+dx)*g.Height+y] = value
		g.Cells[(x+dx)*g.Height+(y+h-1)] = value
	}
	for dy := range h {
		g.Cells[x*g.Height+(y+dy)] = value
		g.Cells[(x+w-1)*g.Height+(y+dy)] = value
	}
}
