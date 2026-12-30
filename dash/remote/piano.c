// Shows the piano (../esp32-piano) on the tablet's Remote screen. Built and started by piano.sh. What goes to the tablet:
// dash/remote.go. What comes from the piano, through its bridge on this PC: main/ui_wire.h.
//
// It sends the values, and the tablet draws them its own way (dash/piano.go), read only.
//
// With --picture it sends the piano's own screen instead (main/ui.c, unchanged). There a tap on the picture's right half is the knob one step right, on the left half one step left, on "press: mute / unmute"
// (Layers screen) its press.
//
// With --demo made-up values, no piano needed. With --demo --picture the drawn keys on the Play screen can be played too (they only light up
// and name the chord), and the chicks' boxes at the bottom switch.
#include <arpa/inet.h>
#include <errno.h>
#include <ifaddrs.h>
#include <math.h>
#include <net/if.h>
#include <netdb.h>
#include <netinet/in.h>
#include <netinet/tcp.h>
#include <poll.h>
#include <stdarg.h>
#include <stdio.h>
#include <string.h>
#include <sys/socket.h>
#include <time.h>
#include <unistd.h>

#include "chord.h"
#include "deck.h"
#include "ui.h"
#include "ui_wire.h"

#define PORT       "21930"
#define STRIP_ROWS 20 // as in the piano's display.c
#define FRAME_MS   33
#define LOST_MS    5000
#define ALIVE_MS   1000  // the tablet wants a frame every few seconds, also when nothing changes
#define SILENT_MS  3000  // the piano sends its screen once a second: this long without is gone
#define KNOB_PORT  21930 // the bridge's, on this PC: lines for the piano
#define PRESS_Y    186   // the Layers screen's "press: mute / unmute", up to the chicks

static uint16_t s_px[CANVAS_W * CANVAS_H], s_sent[CANVAS_W * CANVAS_H];
static ui_state_t s_ui = {
    .pc = true,
    .button = "SLOW ROCK",
    .sound = "Synth",
    .volume = 100,
    .beat = "Breakbeat",
    .beat_bpm = 100,
    .metro_bpm = 100,
    .deck = {DECK_PLAYING, DECK_STOPPED},
    .loop = UI_LOOP_PLAYING,
    .loop_layers = 3,
    .layer_muted = 2,
    .layer_sound = {"Dubstep bass", "Synth", "Piano"},
    .screen = UI_SCREEN_PLAY,
    .grid = {.hits = {0x0505, 0x1010, 0xffff}, .loud = {0x0001, 0x1010, 0x1111}, .bars = 1, .named = 1, .name = "Breakbeat"},
    .check = {.box_volume = 70, .box_tone = 40, .mcp_ok = 1, .ads_ok = {1, 1}},
};
static ui_wire_rx_t s_rx;  // the piano's values
static int s_piano = -1;   // the socket they come from, -1: made-up ones
static double s_heard;     // the last time, 0: never
static unsigned s_packets, s_bad; // from the piano; not understood
static double s_trip;      // ms, the last values' way to the tablet and back
static bool s_picture;     // the piano's own screen instead of the values
static bool s_playing;     // the piano's screen is what the tablet shows
static int s_finger_key = -1; // the drawn key under the finger
static bool s_down;

static double now_ms(void)
{
    struct timespec t;
    clock_gettime(CLOCK_MONOTONIC, &t);
    return t.tv_sec * 1e3 + t.tv_nsec / 1e6;
}

static void make_up(double ms)
{
    static const uint32_t CHORDS[] = {1u << 4 | 1u << 7 | 1u << 11, 1u << 0 | 1u << 4 | 1u << 7,
                                      1u << 7 | 1u << 11 | 1u << 14, 1u << 2 | 1u << 6 | 1u << 9};
    int step = (int)(ms / 150); // a 16th at 100 bpm
    s_ui.keys = s_finger_key >= 0 ? 1u << s_finger_key : step % 16 < 13 ? CHORDS[step / 16 % 4] : 0;
    s_ui.metro_flash = step % 4 ? 0 : step % 16 ? 1 : 2;
    s_ui.metro_on = true;
    s_ui.grid.step = step % 16;
    s_ui.dbg = (ui_debug_t){.load = {20 + step / 7 % 5, 35 + step / 7 % 9}, .heap_kb = 210, .heap_min_kb = 190,
                            .uptime_s = (int)(ms / 1000), .scan_gap_ms = 2, .scan_work_us = 310, .scan_work_max_us = 700};
    for (int i = 0; i < UI_CHECK_POTS; i++) // one of them is turned
        s_ui.check.pot[i] = i == 2 ? (int)(63.5 + 63 * sin(ms / 2000)) : 10 + 12 * i;
    for (int i = 0; i < UI_SCOPE_N; i++) {
        double v = 34 - i * .7 + 16 * sin(ms / 130 + i * .9) + 10 * sin(ms / 310 - i * .4);
        s_ui.scope[i] = (uint8_t)fmax(0, fmin(63, v));
    }
    s_ui.scope_live = true;
    s_ui.scope_frame++;
}

// Takes everything the piano has sent. true: there is something new to draw
static bool listen_piano(void)
{
    uint8_t pkt[UI_WIRE_MAX + 1];
    bool draw = false;
    for (ssize_t n; (n = recv(s_piano, pkt, sizeof(pkt), MSG_DONTWAIT)) >= 0;) {
        ui_wire_result_t r = ui_wire_read(&s_rx, pkt, (size_t)n);
        s_packets++;
        if (r != UI_WIRE_BAD) s_heard = now_ms();
        else s_bad++;
        if (r == UI_WIRE_DRAW) draw = s_playing = true;
    }
    if (s_playing && now_ms() - s_heard > SILENT_MS) {
        s_playing = false;
        ui_wire_rx_init(&s_rx); // what it showed is old when it comes back
        return true;
    }
    return draw;
}

static void knob(const char *move)
{
    char line[16];
    struct sockaddr_in bridge = {
        .sin_family = AF_INET, .sin_port = htons(KNOB_PORT), .sin_addr.s_addr = htonl(INADDR_LOOPBACK)};
    int n = snprintf(line, sizeof(line), "KNOB %s", move);
    sendto(s_piano, line, (size_t)n, MSG_DONTWAIT, (struct sockaddr *)&bridge, sizeof(bridge));
}

static void touched_piano(int x, int y)
{
    if (!s_playing) return;
    if (s_rx.s.screen == UI_SCREEN_LAYERS && y >= PRESS_Y) {
        if (y < UI_FX_Y) knob("press"); // mutes for real, so nothing else around it does anything
        return;
    }
    knob(x < CANVAS_W / 2 ? "-1" : "+1");
}

static void touched(bool down, int x, int y)
{
    bool tap = down && !s_down;
    s_down = down;
    if (s_piano >= 0) {
        if (tap) touched_piano(x, y);
        return;
    }
    bool on_keys = s_ui.screen == UI_SCREEN_PLAY && y >= UI_STRIP_Y - 8 && y < UI_STRIP_Y + UI_STRIP_H + 8;
    if (!down) {
        s_finger_key = -1;
    } else if (on_keys && (tap || s_finger_key >= 0)) {
        int k = (x - UI_LEFT) * UI_KEYS / (CANVAS_W - 2 * UI_LEFT);
        s_finger_key = k < 0 ? 0 : k >= UI_KEYS ? UI_KEYS - 1 : k;
    } else if (tap && y >= UI_FX_Y - 6 && s_ui.screen != UI_SCREEN_BEAT) {
        for (int k = 0; k < 8; k++)
            if (x >= ui_fx_x(k) && x < ui_fx_x(k) + UI_FX_W) s_ui.fx ^= (uint8_t)(1u << k);
    } else if (tap) {
        ui_knob_turn(&s_ui.screen, &s_ui.layer_cursor, x < CANVAS_W / 2 ? -1 : 1, s_ui.loop_layers);
    }
}

static bool send_all(int fd, const void *data, size_t n)
{
    for (const char *p = data; n > 0;) {
        ssize_t k = send(fd, p, n, MSG_NOSIGNAL);
        if (k <= 0) return false;
        p += k;
        n -= (size_t)k;
    }
    return true;
}

// Sends the strips that differ from what was sent last, then the frame's number. -1: the tablet is gone.
static int send_frame(int fd, bool all, uint16_t number)
{
    static uint16_t out[CANVAS_W * CANVAS_H + 2 * CANVAS_H / STRIP_ROWS + 2];
    size_t n = 0;
    canvas_t c = {.px = s_px, .y0 = 0, .h = CANVAS_H};
    if (s_piano < 0) {
        ui_render(&c, &s_ui);
    } else if (s_playing) {
        ui_render(&c, &s_rx.s);
    } else {
        canvas_fill(&c, 0, 0, CANVAS_W, CANVAS_H, UI_BG);
        canvas_text_center(&c, &FONT_TEXT, 100, "Waiting for the piano", RGB(230, 230, 240));
    }
    for (int y = 0; y < CANVAS_H; y += STRIP_ROWS) {
        const size_t size = CANVAS_W * STRIP_ROWS;
        const uint16_t *row = s_px + (size_t)y * CANVAS_W;
        uint16_t *sent = s_sent + (size_t)y * CANVAS_W;
        if (!all && memcmp(row, sent, size * 2) == 0) continue;
        memcpy(sent, row, size * 2);
        out[n++] = (uint16_t)y;
        out[n++] = STRIP_ROWS;
        memcpy(out + n, row, size * 2);
        n += size;
    }
    out[n++] = 0xffff;
    out[n++] = number;
    return send_all(fd, out, n * 2) ? (int)(n * 2) : -1; // a PC is little-endian, as the tablet expects
}

static char s_line[4096];
static size_t s_len;

static void put(const char *format, ...)
{
    va_list args;
    va_start(args, format);
    int n = vsnprintf(s_line + s_len, sizeof(s_line) - s_len, format, args);
    va_end(args);
    s_len += (size_t)n;
    if (s_len >= sizeof(s_line)) s_len = sizeof(s_line) - 1; // no JSON any more: the tablet will say so in its log
}

static void put_text(const char *name, const char *text)
{
    put("\"%s\":\"", name);
    for (const char *c = text ? text : ""; *c; c++) {
        if (*c == '"' || *c == '\\') {
            put("\\%c", *c);
        } else if ((unsigned char)*c >= ' ') {
            put("%c", *c);
        }
    }
    put("\",");
}

static void put_loop(const ui_state_t *s)
{
    static const char *const TEXT[] = {"Empty", "Stopped", "Waiting for a note", "Recording", "Playing", "Adding"};
    char text[40];
    if (s->loop == UI_LOOP_ADDING) {
        snprintf(text, sizeof(text), "Adding layer %d", s->loop_layers);
    } else if ((s->loop == UI_LOOP_PLAYING || s->loop == UI_LOOP_STOPPED) && s->loop_layers > 1) {
        snprintf(text, sizeof(text), "%s, %d layers", TEXT[s->loop], s->loop_layers);
    } else {
        snprintf(text, sizeof(text), "%s", TEXT[s->loop]);
    }
    put_text("loop", text);
    put("\"recording\":%s,\"layers\":[", s->loop == UI_LOOP_RECORDING || s->loop == UI_LOOP_ADDING ? "true" : "false");
    for (int i = 0; i < 4 && i < s->loop_layers; i++) {
        put(i ? ",{" : "{");
        put_text("sound", s->layer_sound[i] ? s->layer_sound[i] : "?");
        put("\"muted\":%s,\"pending\":%s}", s->layer_muted >> i & 1 ? "true" : "false", s->layer_pending >> i & 1 ? "true" : "false");
    }
    put("],");
}

// PianoWay in dash/pianodebug.go
static void put_way(void)
{
    put("\"way\":{\"packets\":%u,\"bad\":%u,\"silent\":%d,\"trip\":%d}", s_packets, s_bad,
        s_heard > 0 ? (int)(now_ms() - s_heard) : -1, (int)ceil(s_trip));
}

// PianoDebug there
static void put_debug(const ui_state_t *s)
{
    const ui_debug_t *d = &s->dbg;
    const ui_check_t *k = &s->check;
    put("\"debug\":{");
    put_text("press", k->press);
    put_text("turned", k->knob);
    put("\"load\":[%d,%d],\"heap\":%d,\"heapmin\":%d,\"signal\":%d,\"uptime\":%d,\"gap\":%d,\"work\":%d,\"workmax\":%d,", d->load[0],
        d->load[1], d->heap_kb, d->heap_min_kb, d->rssi, d->uptime_s, d->scan_gap_ms, d->scan_work_us, d->scan_work_max_us);
    put("\"keychip\":%s,\"knobchips\":[%s,%s],\"boxvolume\":%d,\"boxtone\":%d,\"boxradio\":%d}", k->mcp_ok ? "true" : "false",
        k->ads_ok[0] ? "true" : "false", k->ads_ok[1] ? "true" : "false", k->box_volume, k->box_tone, k->box_radio);
}

// The values as Piano in dash/piano.go has them. s NULL: no piano
static void write_values(const ui_state_t *s)
{
    s_len = 0;
    if (!s) {
        put("{\"none\":true,");
        put_way();
        put("}\n");
        return;
    }
    uint8_t notes[UI_KEYS];
    size_t n = 0;
    char chord[16];
    for (int k = 0; k < UI_KEYS; k++)
        if (s->keys >> k & 1) notes[n++] = s->notes[k] ? s->notes[k] : (uint8_t)(65 + k); // 65: an F, as in ui.c
    chord_name_notes(notes, n, chord, sizeof(chord));
    put("{");
    put_text("chord", chord);
    put_text("sound", s->sound);
    put_text("beat", s->beat);
    put_loop(s);
    put("\"keys\":%u,\"held\":%u,\"bpm\":%d,\"flash\":%d,\"volume\":%d,\"octave\":%d,\"step\":%d,\"radio\":%s,\"effects\":%d,\"live\":%s", s->keys,
        s->held, s->beat ? s->beat_bpm : s->metro_bpm, s->metro_on ? s->metro_flash : 0, ui_percent(s->volume), s->octave, s->grid.step,
        s->check.box_radio == 1 ? "true" : "false", s->fx, s->scope_live ? "true" : "false");
#define PUT_ALL(name, format, count, value)                                  \
    put(",\"" name "\":[");                                                  \
    for (int i = 0; i < (count); i++) put(i ? "," format : format, (value)); \
    put("]")
    PUT_ALL("hits", "%u", UI_BEAT_DRUMS, s->grid.hits[i]);
    PUT_ALL("loud", "%u", UI_BEAT_DRUMS, s->grid.loud[i]);
    PUT_ALL("knobs", "%d", UI_CHECK_POTS, s->check.pot[i]);
    PUT_ALL("spectrum", "%d", UI_SCOPE_N, s->scope[i]);
    put(",");
    put_debug(s);
    put(",");
    put_way();
    put("}\n");
}

static int send_values(int fd)
{
    write_values(s_piano < 0 ? &s_ui : s_playing ? &s_rx.s : NULL);
    return send_all(fd, s_line, s_len) ? (int)s_len : -1;
}

static char **s_hosts; // the tablet's addresses, the best first
static int s_host_count;

// The first address on a network this PC is in right now (the USB cable's is there only while it is plugged in), else the last
static const char *best_host(void)
{
    struct ifaddrs *all, *i;
    const char *best = NULL;
    if (getifaddrs(&all) != 0) return s_hosts[s_host_count - 1];
    for (int k = 0; k < s_host_count && !best; k++) {
        struct in_addr host;
        if (inet_pton(AF_INET, s_hosts[k], &host) != 1) continue;
        for (i = all; i && !best; i = i->ifa_next) {
            if (!i->ifa_addr || i->ifa_addr->sa_family != AF_INET || !i->ifa_netmask || !(i->ifa_flags & IFF_RUNNING)) continue;
            in_addr_t mask = ((struct sockaddr_in *)i->ifa_netmask)->sin_addr.s_addr;
            in_addr_t own = ((struct sockaddr_in *)i->ifa_addr)->sin_addr.s_addr;
            if (((own ^ host.s_addr) & mask) == 0) best = s_hosts[k];
        }
    }
    freeifaddrs(all);
    return best ? best : s_hosts[s_host_count - 1];
}

static int reach(const char *host)
{
    struct addrinfo want = {.ai_family = AF_INET, .ai_socktype = SOCK_STREAM}, *a;
    if (getaddrinfo(host, PORT, &want, &a) != 0) return -1;
    int fd = socket(a->ai_family, a->ai_socktype, 0);
    struct timeval wait = {.tv_sec = LOST_MS / 1000};
    int one = 1;
    setsockopt(fd, SOL_SOCKET, SO_SNDTIMEO, &wait, sizeof(wait)); // for connect() too
    setsockopt(fd, IPPROTO_TCP, TCP_NODELAY, &one, sizeof(one));
    int err = connect(fd, a->ai_addr, a->ai_addrlen);
    freeaddrinfo(a);
    if (err == 0) return fd;
    close(fd);
    return -1;
}

static void show(int fd, const char *host)
{
    const uint16_t size[2] = {CANVAS_W, CANVAS_H};
    if (s_picture ? !send_all(fd, "P1SCREEN", 8) || !send_all(fd, size, sizeof(size)) : !send_all(fd, "P1VALUES", 8)) return;
    uint16_t number = 0, answer[4];
    size_t have = 0;
    bool waiting = false, changed = true;
    double looked = now_ms(), sent_at = 0, next = now_ms(), report = next + 5000, sum = 0, worst = 0;
    long bytes = 0;
    int frames = 0;
    while (true) {
        double now = now_ms();
        if (s_piano >= 0) {
            changed |= listen_piano();
        } else {
            make_up(now);
            changed = true;
        }
        if (!waiting && ((changed && now >= next) || now - sent_at > ALIVE_MS)) {
            changed = false;
            ++number;
            int n = s_picture ? send_frame(fd, sent_at == 0, number) : send_values(fd); // all of the first picture
            if (n < 0) return;
            bytes += n;
            waiting = true;
            sent_at = now;
            next = fmax(next, now - FRAME_MS) + FRAME_MS;
        }
        if (waiting && now - sent_at > LOST_MS) return;
        if (now - looked > 1000) {
            looked = now;
            if (best_host() != host) return; // the cable was plugged in or pulled out
        }
        if (now >= report) {
            if (frames && isatty(1)) // not into the service's log
                printf("%.0f pictures/s, %.0f KB/s, on the screen after %.0f ms, at most %.0f\n", frames / 5.0, bytes / 5000.0,
                       sum / frames, worst);
            fflush(stdout);
            frames = 0, bytes = 0, sum = worst = 0, report = now + 5000;
        }
        // What the piano sends wakes it too, unless there is something to draw already
        struct pollfd p[2] = {{.fd = fd, .events = POLLIN}, {.fd = changed ? -1 : s_piano, .events = POLLIN}};
        int wait = waiting || !changed ? 100 : (int)ceil(fmax(0, next - now_ms()));
        if (s_piano < 0 && !waiting) wait = (int)ceil(fmax(0, next - now_ms()));
        if (poll(p, 2, wait) <= 0 || !p[0].revents) continue;
        ssize_t k = recv(fd, (char *)answer + have, sizeof(answer) - have, 0);
        if (k <= 0) return;
        if ((have += (size_t)k) < sizeof(answer)) continue;
        have = 0;
        if (answer[0] == 'A' && answer[1] == number) {
            double took = now_ms() - sent_at;
            s_trip = took;
            waiting = false, frames++, sum += took, worst = fmax(worst, took);
        } else if (answer[0] == 'T') {
            touched(answer[1], answer[2], answer[3]);
            if (s_piano < 0) next = fmin(next, now_ms()); // show it at once
        }
    }
}

// Where the bridge sends what the piano shows
static int open_piano(void)
{
    int fd = socket(AF_INET, SOCK_DGRAM, 0);
    struct sockaddr_in here = {
        .sin_family = AF_INET, .sin_port = htons(UI_WIRE_PORT), .sin_addr.s_addr = htonl(INADDR_LOOPBACK)};
    if (bind(fd, (struct sockaddr *)&here, sizeof(here)) == 0) return fd;
    fprintf(stderr, "port %d: %s (is another one running?)\n", UI_WIRE_PORT, strerror(errno));
    return -1;
}

int main(int argc, char **argv)
{
    bool demo = false;
    int i = 1;
    for (; i < argc && argv[i][0] == '-'; i++) {
        if (strcmp(argv[i], "--demo") == 0) {
            demo = true;
        } else if (strcmp(argv[i], "--picture") == 0) {
            s_picture = true;
        } else {
            break;
        }
    }
    if (i >= argc) {
        fprintf(stderr, "piano [--demo] [--picture] HOST...\n");
        return 2;
    }
    s_hosts = argv + i;
    s_host_count = argc - i;
    ui_wire_rx_init(&s_rx);
    if (!demo && (s_piano = open_piano()) < 0) return 1;
    puts("Open Remote on the tablet. Ctrl-C ends this.");
    fflush(stdout);
    while (true) {
        const char *host = best_host();
        int fd = reach(host);
        if (fd >= 0) {
            printf("connected to %s\n", host);
            fflush(stdout);
            show(fd, host);
            close(fd);
            s_down = false, s_finger_key = -1;
            puts("not connected any more");
            fflush(stdout);
        }
        sleep(1);
    }
}
