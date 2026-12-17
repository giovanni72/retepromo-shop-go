import assert from 'node:assert/strict';
import test from 'node:test';
import {
    addressLabelError,
    couponCodeError,
    discountError,
    emailError,
    passwordError,
    productIdentity,
    productIdentityError,
} from '../resources/js/composables/formValidation.ts';

const english = (_, en) => en;

test('Customer email catches incomplete addresses, empty labels and invalid dots', () => {
    for (const value of [
        '',
        'a@@b.it',
        'a@.it',
        'a..b@example.test',
        'a@example-.it',
        'a b@example.it',
        'x'.repeat(65) + '@example.test',
    ])
        assert.ok(emailError(value), value);
    assert.equal(emailError(' Ada+demo@esempio.it '), undefined);
    assert.equal(emailError('bad', english), 'Enter a valid email address.');
});

test('Password counts characters for length and UTF-8 bytes for bcrypt', () => {
    assert.ok(passwordError('😀'.repeat(6)));
    const full = 'è'.repeat(36);
    assert.equal(passwordError(full), undefined);
    assert.equal(passwordError(full, full), undefined);
    assert.match(passwordError(full + 'a'), /72 byte/);
    assert.match(passwordError(full, ''), /coincidono/);
    assert.equal(passwordError(full, 'diversa', english), 'The passwords do not match.');
});

test('Coupon codes and discount amounts respect server limits and Italian decimals', () => {
    for (const code of ['-bad', 'x y', 'a'.repeat(41)]) assert.ok(couponCodeError(code));
    assert.equal(couponCodeError(' sconto_01-a '), undefined);
    for (const amount of ['0', '0,00', '-1', '1.2.3', '1.001', '1e2', '10000000000'])
        assert.ok(discountError(amount, 'fixed'), amount);
    for (const amount of ['0,01', '99.90', '100,00']) assert.equal(discountError(amount, 'percent'), undefined);
    assert.ok(discountError('100.01', 'percent'));
    assert.equal(discountError('100.01', 'fixed'), undefined);
});

test('Labels and product codes give local feedback before availability checks', () => {
    for (const label of ['  ', 'a\tb', 'è'.repeat(81)]) assert.ok(addressLabelError(label));
    assert.equal(addressLabelError('è'.repeat(80)), undefined);
    assert.equal(productIdentity('model', ' ab/1+ '), 'AB/1+');
    assert.equal(productIdentity('slug', ' Nuovo-1 '), 'nuovo-1');
    assert.equal(productIdentityError('model', 'ab/1+'), undefined);
    assert.equal(productIdentityError('slug', 'Nuovo-1'), undefined);
    for (const code of ['', '_a', 'a!', 'a'.repeat(65)]) assert.ok(productIdentityError('model', code));
    for (const slug of ['a--b', 'a-', '-a', 'a b', 'a'.repeat(161)]) assert.ok(productIdentityError('slug', slug));
});
