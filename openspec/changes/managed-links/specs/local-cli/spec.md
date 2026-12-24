## ADDED Requirements

### Requirement: Configurations without knowledge
A configuration SHALL be valid with `links` and no `sources`. Commands that need knowledge MUST then fail with a message that no knowledge source is configured. A configuration with neither SHALL remain invalid.

#### Scenario: Links only
- **WHEN** `nexora validate` runs on a valid configuration with packs and links and no sources
- **THEN** it succeeds and reports the number of links

#### Scenario: Resolve without knowledge
- **WHEN** `nexora resolve` runs with the same configuration
- **THEN** it exits 1 stating that no knowledge source is configured
