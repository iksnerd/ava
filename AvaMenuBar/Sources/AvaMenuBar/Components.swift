import SwiftUI

extension View {
    /// Liquid Glass on macOS 26+, the pre-26 bordered look otherwise. For
    /// controls only: the panel itself is already glass there.
    @ViewBuilder func glassButton(prominent: Bool = false) -> some View {
        if #available(macOS 26.0, *) {
            if prominent { buttonStyle(.glassProminent) } else { buttonStyle(.glass) }
        } else {
            if prominent { buttonStyle(.borderedProminent) } else { buttonStyle(.bordered) }
        }
    }
}

extension Menu {
    /// A menu drawn like a small glass button. A Menu ignores the glass button
    /// styles, so on macOS 26+ the effect goes on the control itself.
    @MainActor @ViewBuilder func glassMenu() -> some View {
        if #available(macOS 26.0, *) {
            menuStyle(.button)
                .buttonStyle(.plain)
                .menuIndicator(.hidden)
                .frame(width: 32, height: 20)
                .contentShape(Rectangle())
                .glassEffect(.regular.interactive(), in: .rect(cornerRadius: 6))
        } else {
            menuStyle(.button)
                .buttonStyle(.bordered)
                .menuIndicator(.hidden)
                .controlSize(.small)
                .fixedSize()
        }
    }
}

/// Renders neighbouring glass controls as one group on macOS 26+. No spacing
/// of its own, so they never blend into each other.
struct GlassGroup<Content: View>: View {
    @ViewBuilder var content: Content

    var body: some View {
        if #available(macOS 26.0, *) {
            GlassEffectContainer(spacing: 0) { content }
        } else {
            content
        }
    }
}

extension View {
    /// A group of settings. A quiet fill, not glass: glass belongs on controls,
    /// and glass on glass muddies both.
    func panelCard() -> some View {
        frame(maxWidth: .infinity, alignment: .leading)
            .padding(10)
            .background(.quaternary.opacity(0.5), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
    }
}

/// The small heading over a group of controls.
struct SectionTitle: View {
    let title: String

    init(_ title: String) {
        self.title = title
    }

    var body: some View {
        Text(title)
            .font(.subheadline.weight(.semibold))
            .foregroundStyle(.secondary)
            .accessibilityAddTraits(.isHeader)
    }
}

/// One line of a slider setting: its name, the slider, and the value it is at.
/// `accessory` sits after the value.
struct SliderRow<Accessory: View>: View {
    let title: String
    let value: Binding<Double>
    let range: ClosedRange<Double>
    let valueText: String
    let spokenLabel: String
    let spokenValue: String
    var titleWidth: CGFloat = 52
    var isDisabled = false
    @ViewBuilder var accessory: Accessory

    var body: some View {
        HStack(spacing: 8) {
            Text(title)
                .lineLimit(1)
                .frame(width: titleWidth, alignment: .leading)
                .accessibilityHidden(true)
            Slider(value: value, in: range) { Text(title) }
                .labelsHidden()
                .controlSize(.small)
                .disabled(isDisabled)
                // A disabled slider still renders at its stored position,
                // which would show a number that is not in effect.
                .opacity(isDisabled ? 0.35 : 1)
                .accessibilityLabel(spokenLabel)
                .accessibilityValue(spokenValue)
            Text(valueText)
                .font(.callout.monospacedDigit())
                .foregroundStyle(.secondary)
                .lineLimit(1)
                .frame(width: 48, alignment: .trailing)
                .accessibilityHidden(true)
            accessory
        }
    }
}
