// Canonical Fmind Typst package (@local/fmind:0.1.0): theme, diagrams, briefs, and 16:9 decks.
#import "fmind.typ": *
#import "fmind.typ" as _upstream
#import "_common.typ": active-palette, resolve-palette
#import "slides.typ": *
#import "doc.typ": *

// Accept the local "neutral" palette shorthand on upstream show rules while delegating layout to fmind.typ.
#let fmind-doc(palette: none, ..args) = _upstream.fmind-doc(palette: resolve-palette(palette), ..args)
#let fmind-diagram(palette: none, ..args) = _upstream.fmind-diagram(palette: resolve-palette(palette), ..args)
