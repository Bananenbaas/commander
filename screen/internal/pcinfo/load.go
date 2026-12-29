// SPDX-License-Identifier: GPL-2.0-or-later

package pcinfo

import (
	"math"
	"strings"
	"time"
)

type Load string

const (
	CPU     Load = "the CPU"
	GPU     Load = "the GPU"
	Disk    Load = "the disks"
	Network Load = "the network"
	Memory  Load = "the memory"
)

const longestGap = 5 * time.Second

type link struct {
	id, bytes, bits uint64
}

type source interface {
	processor() (idle, total uint64, err error)
	memory() (float64, error)
	network() ([]link, error)
	disk() (idle float64, ok bool, err error)
	gpu() (engines map[string]float64, ok bool, err error)
	close()
}

type Reader struct {
	from        source
	now         func() time.Time
	last        map[Load]time.Time
	idle, total uint64
	bytes       map[uint64]uint64
}

func (r *Reader) Percent(l Load) (int, bool, error) {
	if r.now == nil {
		r.now = time.Now
	}
	if r.from == nil {
		r.from = newSource()
	}
	if r.last == nil {
		r.last = map[Load]time.Time{}
	}
	now := r.now()
	since := now.Sub(r.last[l])
	v, ok, err := r.read(l, since)
	if err != nil {
		delete(r.last, l)
		return 0, false, err
	}
	r.last[l] = now
	if !ok || l != Memory && since > longestGap {
		return 0, false, nil
	}
	return int(math.Round(min(max(v, 0), 100))), true, nil
}

func (r *Reader) read(l Load, since time.Duration) (float64, bool, error) {
	switch l {
	case CPU:
		idle, total, err := r.from.processor()
		wasIdle, wasTotal := r.idle, r.total
		r.idle, r.total = idle, total
		if err != nil || total <= wasTotal || idle < wasIdle {
			return 0, false, err
		}
		return 100 - 100*float64(idle-wasIdle)/float64(total-wasTotal), true, nil
	case Memory:
		v, err := r.from.memory()
		return v, err == nil, err
	case Network:
		links, err := r.from.network()
		if err != nil {
			return 0, false, err
		}
		return r.traffic(links, since), true, nil
	case Disk:
		idle, ok, err := r.from.disk()
		return 100 - idle, ok, err
	case GPU:
		engines, ok, err := r.from.gpu()
		return busiest(engines), ok, err
	}
	return 0, false, nil
}

func (r *Reader) traffic(links []link, since time.Duration) float64 {
	most := 0.0
	now := map[uint64]uint64{}
	for _, k := range links {
		now[k.id] = k.bytes
		if was, ok := r.bytes[k.id]; ok && k.bytes > was && k.bits > 0 && since > 0 {
			most = max(most, 100*8*float64(k.bytes-was)/since.Seconds()/float64(k.bits))
		}
	}
	r.bytes = now
	return most
}

func busiest(engines map[string]float64) float64 {
	sums := map[string]float64{}
	most := 0.0
	for name, v := range engines {
		if i := strings.Index(name, "luid_"); i >= 0 {
			name = name[i:]
		}
		sums[name] += v
		most = max(most, sums[name])
	}
	return most
}

func (r *Reader) Close() {
	if r.from != nil {
		r.from.close()
		r.from, r.last = nil, nil
	}
}
