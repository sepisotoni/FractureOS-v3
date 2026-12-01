package main

func mirrorCursorOutputPosition(cursorX, cursorY, sourceX, sourceY, sourceWidth, sourceHeight, outputX, outputY, outputWidth, outputHeight int) (int, int, bool) {
	relativeX, relativeY := cursorX-sourceX, cursorY-sourceY
	if sourceWidth <= 0 || sourceHeight <= 0 || outputWidth <= 0 || outputHeight <= 0 ||
		relativeX < 0 || relativeY < 0 || relativeX >= sourceWidth || relativeY >= sourceHeight {
		return 0, 0, false
	}
	return outputX + relativeX*outputWidth/sourceWidth, outputY + relativeY*outputHeight/sourceHeight, true
}
