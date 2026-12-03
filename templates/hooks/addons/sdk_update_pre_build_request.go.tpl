	if addonDeleting(latest) {
		msg := "Addon is currently being deleted"
		ackcondition.SetSynced(latest, corev1.ConditionFalse, &msg, nil)
		return latest, requeueWaitWhileDeleting
	}
	if !addonUpdatable(latest) {
		msg := "Addon is in '" + *latest.ko.Status.Status + "' status"
		ackcondition.SetSynced(latest, corev1.ConditionFalse, &msg, nil)
		if addonHasTerminalStatus(latest) {
			ackcondition.SetTerminal(latest, corev1.ConditionTrue, &msg, nil)
			return latest, nil
		}
		return latest, requeueWaitUntilCanModify(latest)
	}

	if delta.DifferentAt("Spec.Tags") {
		err := syncTags(
			ctx, rm.sdkapi, rm.metrics, 
			string(*latest.ko.Status.ACKResourceMetadata.ARN), 
			aws.ToStringMap(desired.ko.Spec.Tags), aws.ToStringMap(latest.ko.Spec.Tags),
		)
		if err != nil {
			return nil, err
		}
	}
    if !delta.DifferentExcept("Spec.Tags"){
        return desired, nil
    }
	if adopted := adoptObservedAddonVersion(desired, latest, delta); adopted != nil {
		return adopted, nil
	}