# Cecap — Visual and Experience Brief

UX/UI proposal · October 30, 2026

This document complements the existing project files. It does not redefine features, rules, architecture, or contracts. Its purpose is to guide visual decisions and an initial interface exploration.

## 1. Core idea

Create a contemporary neighborhood bulletin board: organized, welcoming, and distinctly Cecap. Architecture inspires the frame; real listings take center stage.

Creative direction: neighborhood modernism.

The interface should convey closeness without looking amateurish, organization without looking like an administrative system, and local identity without becoming a tourism website.

## 2. Assessment of the current screen

Observations from the screenshot, not a diagnosis of the code:

| Observed issue | Effect on the experience | Proposed direction |
| --- | --- | --- |
| Large cards with little content | Excessive scrolling and a sense of emptiness | Reduce purposeless space and deliberately design for missing images |
| Real photography alongside saturated solid-color areas | Disconnected visual languages | Make photography the focal point and use intentional, neutral fallbacks |
| Category, neighborhood, title, and price presented with little variation across listing types | Services and wanted listings look like incomplete product listings | Use a shared visual family with adaptable hierarchy |
| Identity concentrated in the name | Appearance interchangeable with any catalog | Consistent local language, color, and graphic elements |
| Header and filters dominate the entry experience | Little explanation of the value of proximity | A short message, without turning the home screen into a landing page |

Do not assume a particular CSS property is responsible for card sizing. Inspect the implementation before fixing it.

## 3. Cecap as a source of visual inspiration

### Architecture

The earlier research identified references to horizontal lines, modules, pilotis, collective organization, and color in the housing complex designed by Vilanova Artigas, Fábio Penteado, and Paulo Mendes da Rocha.

Proposed interpretation:
- Clear alignment and rhythm between content blocks.
- Subtle graphic elements based on bars and windows.
- A simple brand mark that works at small sizes.
- A neutral base with occasional accents.

Avoid literal architectural references in every component. Historical color references should not be treated as an accurate depiction of the façades today.

### Neighborhood life

The references on memory and identity suggest looking beyond the buildings: everyday offerings, small services, and relationships between neighbors.

Proposed interpretation:
- Real photos, without replacing the community with generic stock imagery.
- Direct, approachable copy.
- Neighborhood information as reading context, without excessive badges.
- A design that accommodates homemade photos and uneven content, not just perfect catalog images.

### Greenery and shared spaces

Green is a proposed identity direction inspired by the references to green areas and shared spaces found in the research, not an official neighborhood color.

## 4. Proposed visual identity

### Initial palette

| Role | Color | Intent |
| --- | --- | --- |
| Background | #F7F6F2 | A light, slightly warm base |
| Surface | #FFFFFF | Clean content surfaces |
| Primary | #245B46 | Branding, actions, and selection |
| Terracotta | #BC6548 | Graphic accent |
| Soft yellow | #E8C66A | Occasional emphasis |
| Text | #252925 | Primary reading color |

This is a proposed palette, not one sampled from photos or validated with residents. Check contrast in actual combinations. Do not turn every category into a large area of color.

### Typography

A readable sans serif with subtle personality. Before adding a font, evaluate the existing one.

Exploratory scale, subject to adjustment:
- Metadata: 13–14 px.
- Controls and body text: 16 px.
- Card title: 16–18 px.
- Price: 18–22 px.
- Section heading: 20–24 px.
- Introductory message on mobile: 26–32 px.

Build hierarchy through size, weight, and spacing; do not emphasize everything at once. Do not infer CSS sizes from the resolution of the shared image.

### Spacing and surfaces

- Initial spacing scale: 4, 8, 12, 16, 24, 32, and 48 px.
- Initial card padding: 12–16 px.
- Initial corner radii: 12–16 px for cards, adjusted to suit the overall design.
- A light border or subtle shadow; avoid puffy-looking cards.
- Use more space between sections than between related pieces of information.

These values are starting points, not rigid specifications.

### Branding

Explore a typographic lockup with “Cecap” emphasized and “Marketplace” secondary. An optional symbol could use horizontal lines, small windows, and a suggestion of pilotis.

Do not make a logo redesign a prerequisite for improving the home screen. Any permanent change to the brand mark or app icon requires approval.

## 5. Home screen: composition and rhythm

### Header

Compact, aligned with the content, and not competing with the feed. The brand, existing primary action, and menu should have distinct visual weights. On mobile, avoid combining a wide logo, an oversized button, and a cramped menu.

### Introduction

Proposed copy:

> Between neighbors, everything is closer.
> Products, services, and items to pass on from Cecap and nearby neighborhoods.

Alternative:

> What you need could be right nearby.

Use no more than one introductory message. No carousel, background photograph, or tall banner. If the introduction makes it harder to reach the listings, shorten or remove it.

### Filters

- A more restrained treatment than the current one, while keeping selection clear.
- Avoid the appearance of several competing primary buttons.
- Make selection recognizable through more than color alone.
- If horizontal scrolling is used, make the continuation apparent.

### Feed

Show more useful content per screen without shrinking everything. Compare one and two columns on mobile using real titles and images. Do not lock in two columns simply because the screenshot uses that composition.

On desktop, constrain content width and card expansion. A wide screen does not require giant cards.

## 6. Cards: key decisions

### Anatomy

Test this as a baseline:
1. Photo, when available.
2. Title.
3. Price, when available.
4. Category and neighborhood at a secondary level.

Compare with metadata above the title only if it improves readability. Avoid creating too many variants unnecessarily.

### With a photo

Compare 4:3 and 1:1 using food, furniture, clothing, and portrait-oriented photos. Choose a ratio based on actual results, not abstract preference.

- No distortion.
- Cropping that does not cut out the main subject.
- No important text overlays by default.
- Reserve media space during loading.
- Make the photo large enough to support a decision, not merely decorate the card.

### Without a photo

Compare two hypotheses in the first sample:

A. Compact text-based composition: a strong title, useful information, and an optional small icon.

B. Neutral media area: subtle, intentional graphics that maintain visual rhythm alongside cards with photos.

Choose based on readability and feed density. Do not automatically accept a large blank area or a saturated color panel as the solution.

Do not adopt masonry merely to hide gaps. Consider reading flow, ordering, and layout maintenance.

### By listing type

- Product: image and price can lead.
- Service: the name of the offering can take greater prominence.
- Wanted listing: the need should be understood quickly.

The distinction should come from hierarchy, not three disconnected visual identities.

### Challenging content

Evaluate titles spanning two or more lines, long prices, missing images, long neighborhood names, and sequences of multiple listings without photos.

Limiting titles to two lines is a hypothesis, provided the result still allows listings to be distinguished. Do not invent data to balance the layout.

### Interaction

Use a clear clickable area, visible focus, and hover effects that do not shift the layout. Avoid nested actions and height changes during interaction.

## 7. Visual continuity

### Listing detail

Provide a natural continuation of the card: media, title, price, and description with consistent hierarchy. The contact area should feel like part of the listing, not a separate promotional banner.

Explanations beside the action are preferable to standalone icons or generic errors. Secondary information should not push the primary action excessively far down on mobile.

### Form

- Visible labels.
- Task-based grouping with few levels of visual hierarchy.
- Short help text near the relevant field.
- Localized errors that do not clear entered content.
- Understandable media states.
- Do not create a wizard merely to modernize the appearance.

## 8. Copy and interface states

Use a human, straightforward tone without advertising promises.

Example wording:
- “Recent listings.”
- “Try again.”
- “There are no listings in this category yet.”

Avoid “the best platform,” “100% safe,” and badges suggesting guarantees that do not exist.

Design the following within the same visual system:
- Loading: a lightweight skeleton compatible with the final layout.
- Empty state: a short message and a relevant action, when one exists.
- Error: a simple explanation and a retry action.
- Missing image: a planned variant.
- Broken image: a fallback distinct from endless loading.
- Action in progress: localized feedback.
- Success: proportionate confirmation, without excessive notifications.

## 9. Responsiveness and visual accessibility

- Check 360, 390, 768, and 1280 px, as well as intermediate widths.
- Check enlarged text and the absence of page-level overflow.
- Preserve reading order and keyboard navigation.
- Use visible focus and accessible names for icons.
- Validate WCAG AA contrast in the combinations used.
- Do not communicate states through color alone.
- Consider touch targets close to 44 × 44 px as a design reference where applicable.
- Avoid decorative animation; respect reduced-motion preferences.
- Fixed elements must not cover content.

## 10. Moodboard and references

Organize the moodboard into three groups:
1. Form: horizontal lines, pilotis, modules, and proportions.
2. Everyday life: real offering photos and neighborhood communication.
3. Interface: cards, typography, filters, and missing-photo treatments.

Each reference should inform a decision. Do not collect images solely because their colors are similar.

### Sources gathered in the earlier research

- Enciclopédia Itaú Cultural — architectural context, authorship, and historical color references:
  https://enciclopedia.itaucultural.org.br/obras/123235-conjunto-habitacional-zezinho-magalhaes-prado-parque-cecap
- Nelson Kon — photography, proportions, horizontal lines, and pilotis:
  https://www.nelsonkon.com.br/conjunto-habitacional-cecap/
- AAPAH — a local perspective on modernist history:
  https://aapah.org.br/cecap-modernista/
  https://aapah.org.br/wp-content/uploads/2021/01/Cecap-final.pdf
- Scortecci — Cecap Guarulhos: histórias, identidades e memórias:
  https://www.scortecci.com.br/lermais_materias.php?cd_materias=6516
- QuintoAndar — a supplementary commercial reference on everyday life and shared spaces:
  https://www.quintoandar.com.br/regioes-atendidas/parque-cecap-guarulhos-sp-brasil-rp0wtgr9dq

This revision did not repeat the public-source research. External photographs are references, not assets automatically authorized for use. The direction has not yet been validated with residents.

## 11. Initial exploration in Claude Code

Use the existing documents for product context and this brief for visual guidance, without duplicating the product specification.

First sample:
- Header and short message.
- Existing filters.
- Card with a real photograph.
- Service card without a photo.
- Wanted-listing card with a long title.
- A variation with missing information.
- Empty and error states.
- Mobile and desktop views.

Do not extend the redesign to every screen before evaluating this sample. Do not add features to fill the layout.

Evaluation questions:
1. Does the identity work beyond the name “Cecap”?
2. Does the content attract more attention than the decoration?
3. Does the card without a photo look intentional?
4. Does the feed show more useful information without losing readability?
5. Does the layout accommodate real, uneven listings?
6. Does the introduction help, or merely delay browsing?

When presenting the sample, explain the hierarchy, media, typography, and rhythm decisions. Separate what has been checked from what still requires evaluation.
