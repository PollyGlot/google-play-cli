# Google Cloud and Firebase APIs beyond Play

gplay adds no command for Google Cloud or Firebase products: no Firebase App
Distribution, no Firebase Test Lab, no Pub/Sub setup for real-time developer
notifications. The Cloud Storage calls behind `gplay reports` and
`gplay reviews history` stay: they read the bucket where Play itself exports
its reports.

## Why this is out of scope

[ADR-0026](../docs/adr/0026-maximal-admin-api-coverage.md) covers the Play
admin APIs. Each candidate would add an API family to track, the broad
`cloud-platform` scope, and permissions granted through Cloud IAM, which
`gplay auth doctor` cannot explain. Each job already has an official tool:

- Firebase App Distribution: `firebase-tools` or the Gradle plugin.
- Firebase Test Lab: `gcloud firebase test android run`, whose exit code can
  gate a `gplay releases promote`.
- Real-time developer notifications: `gcloud` creates the topic and grants the
  publisher role; the last step has no API and stays in Play Console.

Keyless authentication (#970) is not concerned: it changes how gplay signs in,
not which APIs it calls.

## Prior requests

- #984: "[arch] Scope decision: Google Cloud and Firebase APIs beyond Play"
- #985: "PRD: Firebase App Distribution"
- #986: "PRD: real-time developer notifications setup (Pub/Sub topic and IAM)"
- #988: "Parking: Firebase Test Lab Robo run before promote"
