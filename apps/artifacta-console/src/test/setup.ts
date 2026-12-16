import "@testing-library/jest-dom/vitest";

// jsdom has no scrolling; the docs page scrolls on navigation.
window.scrollTo = () => {};
Element.prototype.scrollIntoView = () => {};
