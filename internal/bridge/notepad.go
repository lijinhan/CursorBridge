package bridge

import "cursorbridge/internal/notepad"

func (s *ProxyService) ListNotes() (map[string]string, error) {
	return (notepad.Store{Dir: s.cfgDir}).List()
}
func (s *ProxyService) SaveNote(previous, name, text string) (map[string]string, error) {
	return (notepad.Store{Dir: s.cfgDir}).Save(previous, name, &text)
}
func (s *ProxyService) DeleteNote(name string) (map[string]string, error) {
	return (notepad.Store{Dir: s.cfgDir}).Save(name, "", nil)
}
