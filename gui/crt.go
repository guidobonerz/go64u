package gui

import (
	"strings"

	drazui "github.com/guidobonerz/drazui_go"
)

// CRT modes of a monitor panel; the toolbar button cycles through them.
const (
	crtOff     = iota
	crtLite    // light scanlines only (shader)
	crtClassic // scanlines and phosphor glow, composed from two layers (see renderCRT)
	crtTV      // a TV set: scanlines, shadow mask, bloom, curved glass, vignette (shader)
	crtModes
)

var crtModeNames = [crtModes]string{"off", "lite", "CRT", "TV"}

// crtShaders holds the shader of each mode that is drawn with one. The
// values are those of the "lite" and "tv" monitor profiles of mimic.
var crtShaders = [crtModes]*drazui.Shader{
	//                                           scanlines gamma mask pitch bloom curvature vignette
	crtLite: {Source: crtShaderSource, Params: []float32{0.25, 1.0, 0.0, 3.0, 0.0, 0.0, 0.0}},
	crtTV:   {Source: crtShaderSource, Params: []float32{0.25, 1.15, 0.3, 3.5, 0.25, 0.08, 0.25}},
}

// parseCrtMode maps the CrtMode value of the config file to a mode: "lite",
// "crt" or "tv"; "true" (the former on/off flag) is "crt", anything else off.
func parseCrtMode(s string) int {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "lite":
		return crtLite
	case "crt", "true", "on":
		return crtClassic
	case "tv":
		return crtTV
	}
	return crtOff
}

// setCrtMode switches the CRT mode of the device's monitor. Cast and
// recording only know the classic effect: it is on in every mode but off.
func (dev *deviceUI) setCrtMode(mode int) {
	dev.crtMode = mode
	dev.crtOn = mode == crtClassic
	if dev.castRenderer != nil {
		dev.castRenderer.SetCrt(mode != crtOff)
	}
	if dev.recRenderer != nil {
		dev.recRenderer.SetCrt(mode != crtOff)
	}
}

// crtShaderSource is the CRT stage of mimic (video-crt/src/shaders/crt.wgsl)
// in GLSL 1.20, reduced to what the two modes need: curvature with a soft,
// round-cornered edge, linear horizontal resampling, scanlines whose beam
// width follows brightness, bloom from a fixed 7-tap glow, a shadow mask in
// screen pixels, vignette and output gamma.
const crtShaderSource = `#version 120
uniform sampler2D tex;
uniform vec2 srcSize;
uniform float params[16];

vec3 fetch(float x, float y) {
	vec2 p = clamp(vec2(x, y), vec2(0.0), srcSize - 1.0);
	return texture2D(tex, (p + 0.5) / srcSize).rgb;
}

// Glow around a source pixel.
vec3 glow(float x, float y) {
	return 0.2 * fetch(x, y)
		+ 0.15 * (fetch(x - 1.0, y) + fetch(x + 1.0, y))
		+ 0.1 * (fetch(x - 2.0, y) + fetch(x + 2.0, y))
		+ 0.15 * (fetch(x, y - 1.0) + fetch(x, y + 1.0));
}

// Shadow mask (dot triads, every second row shifted by half a triad):
// per-channel factors of the screen pixel at p.
vec3 mask(vec2 p, float s, float pitch) {
	if (s <= 0.0) {
		return vec3(1.0);
	}
	float shift = mod(floor(p.y / (pitch * 0.5)), 2.0) * 0.5;
	float t = fract(p.x / pitch + shift);
	vec3 d0 = abs(vec3(t) - (vec3(0.0, 1.0, 2.0) + 0.5) / 3.0);
	vec3 w = clamp(vec3(1.0) - min(d0, vec3(1.0) - d0) * 3.0, 0.0, 1.0);
	return (vec3(1.0) - s * (vec3(1.0) - w)) / (1.0 - s / 3.0);
}

// How much of the picture the curved position c (-1..1) still shows: 1
// inside, falling smoothly to 0 across the round-cornered edge.
float edge(vec2 c, vec2 outSize) {
	vec2 hs = outSize * 0.5; // not "half": a reserved word, Mesa rejects it
	float r = 0.03 * outSize.y;
	vec2 q = abs(c) * hs - hs + vec2(r);
	float d = r - (length(max(q, vec2(0.0))) + min(max(q.x, q.y), 0.0));
	return smoothstep(0.0, 1.0, (d + 1.0) / 1.5);
}

void main() {
	float scanlines = params[0];
	float gamma = params[1];
	float bloom = params[4];
	float k = params[5];
	float vignette = params[6];

	vec2 uv = gl_TexCoord[0].xy;
	// Size of the whole picture on screen, in pixels.
	vec2 outSize = 1.0 / max(vec2(abs(dFdx(uv.x)), abs(dFdy(uv.y))), vec2(1e-6));
	vec2 c = uv * 2.0 - 1.0;
	float cover = 1.0;
	if (k > 0.0) {
		c = c * ((1.0 + k * dot(c, c)) / (1.0 + k));
		cover = edge(c, outSize);
	}
	vec2 p = (c + 1.0) * 0.5 * outSize;

	float scaleY = outSize.y / srcSize.y;
	// Below two screen pixels per line the gaps cannot be resolved and would
	// only show as moire: fade the scanlines out.
	scanlines *= clamp(scaleY - 1.0, 0.0, 1.0);
	float ly = p.y / scaleY;
	float sy = floor(ly);

	// Centre-aligned linear resampling along the line.
	float pos = max(p.x * srcSize.x / outSize.x - 0.5, 0.0);
	float x0 = floor(pos);
	float t = pos - x0;
	vec3 col = mix(fetch(x0, sy), fetch(x0 + 1.0, sy), t);

	// 0 at the beam centre, 1 in the gap between lines; bright pixels have
	// wider beams than dark ones.
	float offset = scaleY > 1.0 ? abs(fract(ly) * 2.0 - 1.0) : 0.0;
	float beam = 0.5 + 0.5 * dot(col, vec3(0.299, 0.587, 0.114));
	float falloff = min(offset / max(beam, 0.01), 1.0);
	vec3 lit = col * (1.0 - scanlines * falloff * falloff);
	if (bloom > 0.0) {
		vec3 g = mix(glow(x0, sy), glow(x0 + 1.0, sy), t);
		lit += bloom * g * g;
	}
	lit *= mask(gl_FragCoord.xy, params[2], max(params[3], 1.0));
	lit *= max(1.0 - vignette * 0.5 * dot(c, c), 0.0) * cover;
	gl_FragColor = vec4(pow(clamp(lit, 0.0, 1.0), vec3(1.0 / max(gamma, 0.01))), 1.0);
}
`
