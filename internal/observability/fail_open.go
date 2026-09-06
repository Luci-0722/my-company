package observability

// recoverObservation 只放在诊断边界，不能包裹业务执行，避免把业务异常当作遥测故障吞掉。
func (s *Service) recoverObservation() {
	if recover() == nil || s == nil {
		return
	}
	s.noteDropped(writeItem{})
	s.setError("部分诊断记录未能采集，任务执行不受影响")
}
