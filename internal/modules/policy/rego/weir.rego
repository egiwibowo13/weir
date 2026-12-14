# Lists the policies that match one request. The policies are data, so this
# module never changes with them (plan 8.3, Q21).
package weir

import rego.v1

matches contains i if {
	some i, policy in data.weir.policies
	when := policy.when
	object.get(when, "direction", "input") == input.direction
	listed(when, "data_class", input.data_class)
	listed(when, "provider_kind", input.provider_kind)
	listed(when, "provider", input.provider)
	listed(when, "application", input.application)
	detected(when)
	posture(when)
}

# A condition that is not written always holds. A list holds any of its values.
listed(conditions, name, _) if not conditions[name]

listed(conditions, name, value) if value in conditions[name]

detected(when) if not when.detection

detected(when) if {
	some found in input.detections
	found in when.detection
}

posture(when) if not when.provider_posture

posture(when) if {
	conditions := when.provider_posture
	listed(conditions, "zero_retention", input.posture.zero_retention)
	listed(conditions, "training_use", input.posture.training_use)
}
