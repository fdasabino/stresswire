package proxy

const responseBufferSize = 32 << 10

// responseBuffers shares reusable copy buffers across snapshots. The channel caps
// idle memory, and the handler limit caps the number a request can borrow.
type responseBuffers chan []byte

func (p responseBuffers) Get() []byte {
	select {
	case buffer := <-p:
		return buffer
	default:
		return make([]byte, responseBufferSize)
	}
}

func (p responseBuffers) Put(buffer []byte) {
	clear(buffer)
	select {
	case p <- buffer:
	default:
	}
}
