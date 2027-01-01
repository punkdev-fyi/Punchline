// CoreMIDI input: one client and one input port connected to every source.
// MIDI 1.0 arrives as Universal MIDI Packets; channel voice (type 2) and
// system (type 1) words are handed to Go as status/data bytes.

#include <CoreMIDI/CoreMIDI.h>
#include "coremidi_darwin.h"
#include "_cgo_export.h"

static MIDIClientRef gClient;
static MIDIPortRef gPort;

// umpWords is the size of a UMP message from its type nibble.
static UInt32 umpWords(UInt32 type) {
	switch (type) {
	case 0x0: case 0x1: case 0x2: case 0x6: case 0x7: return 1;
	case 0x3: case 0x4: case 0x8: case 0x9: case 0xA: return 2;
	case 0xB: case 0xC: return 3;
	default: return 4;
	}
}

int pl_midi_open(void) {
	if (gClient) return 0;
	OSStatus status = MIDIClientCreateWithBlock(CFSTR("Punchline"), &gClient, ^(const MIDINotification *notification) {
		if (notification->messageID == kMIDIMsgSetupChanged) goMIDISetupChanged();
	});
	if (status != noErr) return status;
	status = MIDIInputPortCreateWithProtocol(gClient, CFSTR("Punchline In"), kMIDIProtocol_1_0, &gPort,
		^(const MIDIEventList *list, void *reference) {
			uint32_t source = (uint32_t)(uintptr_t)reference;
			const MIDIEventPacket *packet = &list->packet[0];
			for (UInt32 i = 0; i < list->numPackets; i++) {
				for (UInt32 wordIndex = 0; wordIndex < packet->wordCount;) {
					UInt32 word = packet->words[wordIndex];
					UInt32 type = word >> 28;
					if (type == 0x1 || type == 0x2)
						goMIDIEvent(source, (uint8_t)(word >> 16), (uint8_t)(word >> 8), (uint8_t)word);
					wordIndex += umpWords(type);
				}
				packet = MIDIEventPacketNext(packet);
			}
		});
	if (status != noErr) {
		MIDIClientDispose(gClient);
		gClient = 0;
	}
	return status;
}

void pl_midi_close(void) {
	if (gPort) MIDIPortDispose(gPort);
	if (gClient) MIDIClientDispose(gClient);
	gPort = 0;
	gClient = 0;
}

int pl_midi_source_count(void) {
	return (int)MIDIGetNumberOfSources();
}

int pl_midi_source(int index, int32_t *uniqueID, char *name, int nameSize) {
	MIDIEndpointRef endpoint = MIDIGetSource((ItemCount)index);
	if (!endpoint) return -1;
	SInt32 value = 0;
	MIDIObjectGetIntegerProperty(endpoint, kMIDIPropertyUniqueID, &value);
	*uniqueID = value;
	name[0] = 0;
	CFStringRef displayName = NULL;
	if (MIDIObjectGetStringProperty(endpoint, kMIDIPropertyDisplayName, &displayName) == noErr && displayName) {
		CFStringGetCString(displayName, name, nameSize, kCFStringEncodingUTF8);
		CFRelease(displayName);
	}
	return 0;
}

int pl_midi_connect(int index, int32_t uniqueID) {
	MIDIEndpointRef endpoint = MIDIGetSource((ItemCount)index);
	if (!endpoint) return kMIDIObjectNotFound;
	return MIDIPortConnectSource(gPort, endpoint, (void *)(uintptr_t)(uint32_t)uniqueID);
}

void pl_midi_run(void) {
	CFRunLoopRun();
}
