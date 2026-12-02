# Changelog

## v0.44.2 - 2026-12-02
### Fixed
* Do not read all sysfs attributes of every device for disabled verbose logs; cuts startup CPU about 3.5 times

## v0.44.1 - 2026-09-11
### Fixed
* Check if a matched network interface is RDMA enabled before registering it to kubernetes

## v0.44.0 - 2026-09-10
### Added
* Expose total and maximum discovery queue backlog at /metrics.
### Fixed
* Stop dropping udev events by introducing new queue before each sink

## v0.43.1 - 2026-09-09
### Added
* Add a Changie release-PR workflow and publish Git tags with release notes after merge, without uploading build artifacts.

## v0.43.0 - 2026-05-27
