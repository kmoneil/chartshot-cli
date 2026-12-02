//! Prints the site's examples as one JSON array on stdout, for
//! tools/genexamples, which runs it as
//!
//!     zig run --dep examples -Mroot=dump.zig -Mexamples=<site>/app/examples.zig
//!
//! Zig reads the site's file itself, so an option the site builds at
//! compile time (the calendar's year of days) comes out exactly as the
//! site serves it, and nothing here copies how it is made.

const std = @import("std");
const examples = @import("examples");

const Entry = struct {
    slug: []const u8,
    name: []const u8,
    family: []const u8,
    about: []const u8,
    of: []const u8,
    variant: []const u8,
    width: u32,
    height: u32,
    option: []const u8,
};

pub fn main(init: std.process.Init) !void {
    const a = init.arena.allocator();
    var list: [examples.all.len]Entry = undefined;
    for (examples.all, 0..) |e, i| list[i] = .{
        .slug = e.slug,
        .name = e.name,
        .family = if (e.family) |f| @tagName(f) else "",
        .about = e.about,
        .of = e.of,
        .variant = e.variant,
        .width = e.width,
        .height = e.height,
        .option = e.option,
    };
    const bytes = try std.json.Stringify.valueAlloc(a, list, .{});
    var buf: [4096]u8 = undefined;
    var out = std.Io.File.stdout().writerStreaming(init.io, &buf);
    try out.interface.writeAll(bytes);
    try out.interface.writeAll("\n");
    try out.interface.flush();
}
