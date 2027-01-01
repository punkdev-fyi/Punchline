// Native half of the CoreMIDI backend (coremidi_darwin.c).
#include <stdint.h>

int pl_midi_open(void);  // OSStatus
void pl_midi_close(void);
int pl_midi_source_count(void);
// pl_midi_source fills uniqueID and name for the source at index; returns 0 on success.
int pl_midi_source(int index, int32_t *uniqueID, char *name, int nameSize);
int pl_midi_connect(int index, int32_t uniqueID); // OSStatus
void pl_midi_run(void);  // CFRunLoopRun on the calling thread
