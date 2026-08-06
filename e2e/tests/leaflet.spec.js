const { test, expect } = require("@playwright/test");

const RED = "rgb(230, 57, 70)";
const YELLOW = "rgb(244, 196, 48)";

test("renders one marker per restaurant, colored by status", async ({ page }) => {
  await page.goto("/");

  const markers = page.locator(".leaflet-marker-icon");
  await expect(markers).toHaveCount(3);
  for (let i = 0; i < 3; i++) {
    await expect(markers.nth(i).locator("div")).toHaveCSS("background-color", RED);
  }
});

test("clicking a marker cycles its status and persists across reload", async ({ page }) => {
  await page.goto("/");

  const firstMarker = page.locator(".leaflet-marker-icon").first();
  const colorDiv = firstMarker.locator("div");
  await expect(colorDiv).toHaveCSS("background-color", RED);

  await firstMarker.click();
  await expect(colorDiv).toHaveCSS("background-color", YELLOW);

  await page.reload();
  await expect(page.locator(".leaflet-marker-icon").first().locator("div")).toHaveCSS(
    "background-color",
    YELLOW
  );
});

test("clicking a marker shows its name in a popup", async ({ page }) => {
  await page.goto("/");

  await page.locator(".leaflet-marker-icon").first().click();
  await expect(page.locator(".leaflet-popup-content")).toContainText("Fixture Bistro");
});
