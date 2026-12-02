package plugin

import (
	"k8s.io/klog/v2"

	"github.com/ydb-platform/udev-manager/internal/mux"
	"github.com/ydb-platform/udev-manager/internal/udev"
)

// Scatter subscribes to a udev [Discovery] and dynamically creates or updates
// [Resource] instances as matching devices are added or removed. Each unique
// ResourceTemplate produced by the templater gets its own Resource.
type Scatter[T Instance] struct {
	templater FromDevice[*ResourceTemplate]
	mapper    FromDevice[[]T]
	registry  *Registry
	routes    map[ResourceTemplate]Resource
}

// NewScatter creates a [Scatter] that subscribes to d and routes matching
// devices to resources via templater and mapper. It returns a CancelFunc that
// unsubscribes and stops the scatter goroutine.
func NewScatter[T Instance](
	d udev.Discovery,
	registry *Registry,
	templater FromDevice[*ResourceTemplate],
	mapper FromDevice[[]T],
) mux.CancelFunc {
	scatter := &Scatter[T]{
		templater: templater,
		mapper:    mapper,
		registry:  registry,
		routes:    make(map[ResourceTemplate]Resource),
	}
	ch := make(chan udev.Event, 1)

	go scatter.run(ch)

	return d.Subscribe(mux.SinkFromChan(ch))
}

// avoid calling dev.Debug() if v5 is not enabled
// see how expensive it is: https://github.com/ydb-platform/udev-manager/pull/25#issuecomment-7293060416
func logDeviceV5(format string, dev udev.Device) {
	if v := klog.V(5); v.Enabled() {
		v.Infof(format, dev.Debug())
	}
}

func (s *Scatter[T]) added(dev udev.Device) {
	if dev == nil {
		klog.Errorf("device is nil")
		return
	}
	template, err := s.templater(dev)
	if err != nil {
		klog.Errorf("failed to create resource template for device %q, caused by %q", dev.Debug(), err.Error())
		return
	}

	if template == nil {
		logDeviceV5("unmatched device: %q, template is nil", dev)
		return
	}

	instances, err := s.mapper(dev)
	if err != nil {
		klog.Errorf("failed to map device %q to instances, caused by %q", dev.Debug(), err.Error())
		return
	}
	if len(instances) == 0 {
		logDeviceV5("unmatched device: %q, mapper returned no instances", dev)
		return
	}

	logDeviceV5("Init: Matched device: %q", dev)

	if res, ok := s.routes[*template]; ok {
		klog.V(5).Infof("Init: Matched resource: %s", res.Name())
		if err := res.Submit(HealthEvent{
			Instances: unpack(instances...),
			Health:    Healthy{},
		}); err != nil {
			klog.Errorf("failed to submit health event for %s: %v", res.Name(), err)
		}
		return
	}

	instanceMap := make(map[Id]Instance, len(instances))
	for _, instance := range instances {
		instanceMap[instance.Id()] = instance
	}
	res := newResource(*template, instanceMap)

	err = s.registry.Add(res)
	if err != nil {
		klog.Errorf("failed to add resource %s: %v", res.Name(), err)
		res.Close()
		return
	}
	s.routes[*template] = res
}

func (s *Scatter[T]) removed(dev udev.Device) {
	if dev == nil {
		klog.Errorf("device is nil")
		return
	}
	template, err := s.templater(dev)
	if err != nil {
		klog.Errorf("failed to create resource template for 'Removed' event for device %q, caused by %q", dev.Debug(), err.Error())
		return
	}

	if template == nil {
		logDeviceV5("unmatched device: %q, template is nil", dev)
		return
	}

	instances, err := s.mapper(dev)
	if err != nil {
		klog.Errorf("failed to map device %q to instances for 'Removed', caused by %q", dev.Debug(), err.Error())
		return
	}
	if len(instances) == 0 {
		logDeviceV5("unmatched device: %q, mapper returned no instances for 'Removed'", dev)
		return
	}

	logDeviceV5("Removed: Matched device: %q", dev)

	if res, ok := s.routes[*template]; ok {
		klog.V(5).Infof("Removed: Matched resource: %s", res.Name())
		if err := res.Submit(HealthEvent{
			Instances: unpack(instances...),
			Health:    Unhealthy{},
		}); err != nil {
			klog.Errorf("failed to submit health event for %s: %v", res.Name(), err)
		}
	} else {
		klog.Errorf("failed to find resource for 'Removed' event for device %q", dev.Debug())
	}
}

func unpack[T Instance](instances ...T) []Instance {
	result := make([]Instance, len(instances))
	for i, instance := range instances {
		result[i] = instance
	}
	return result
}

func (s *Scatter[T]) run(evCh <-chan udev.Event) {
	for ev := range evCh {
		switch ev := ev.(type) {
		case udev.Init:
			for _, dev := range ev.Devices {
				s.added(dev)
			}
		case udev.Added:
			s.added(ev.Device)
		case udev.Removed:
			s.removed(ev.Device)
		}
	}
}
